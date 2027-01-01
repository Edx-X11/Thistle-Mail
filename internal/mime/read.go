package mime

import (
	"bytes"
	"encoding/base64"
	"io"
	stdmime "mime"
	"mime/quotedprintable"
	"net/mail"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/old"
)

// Header keeps every value of each field, by lower-case name.
type Header map[string][]string

func (h Header) Get(k string) string {
	if v := h[strings.ToLower(k)]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// Split takes a message or part apart into its header and body.
func Split(b []byte) (Header, []byte) {
	h, last := Header{}, ""
	for len(b) > 0 {
		var line []byte
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			line, b = b[:i], b[i+1:]
		} else {
			line, b = b, nil
		}
		line = bytes.TrimRight(line, "\r")
		if len(line) == 0 {
			break
		}
		if line[0] == ' ' || line[0] == '\t' {
			if v := h[last]; len(v) > 0 && len(v[len(v)-1]) < 1<<16 {
				v[len(v)-1] += " " + strings.TrimSpace(string(line))
			}
			continue
		}
		k, v, ok := strings.Cut(string(line), ":")
		if !ok {
			continue
		}
		last = strings.ToLower(strings.TrimSpace(k))
		h[last] = append(h[last], strings.TrimSpace(v))
	}
	return h, b
}

var word = regexp.MustCompile(`=\?([^?\s]+)\?([bBqQ])\?([^?]*)\?=`)
var between = regexp.MustCompile(`(=\?[^?\s]+\?[bBqQ]\?[^?]*\?=)\s+(=\?)`)

// Words decodes =?utf-8?B?...?= words. One in a character set it doesn't know stays as it is, for the page to decode.
func Words(s string) string {
	if len(s) > 1<<15 { // nobody writes a subject this long by accident
		s = s[:1<<15]
	}
	if !strings.Contains(s, "=?") {
		t, _ := Decode("", []byte(s))
		return t
	}
	for i := 0; i < 2; i++ { // twice, because matches can't share a word
		s = between.ReplaceAllString(s, "$1$2")
	}
	// Neighbouring words of one kind are joined before decoding: some programs cut a letter in half between them
	var o strings.Builder
	var raw []byte
	set, orig := "", ""
	flush := func() {
		if set != "" {
			if t, ok := Decode(set, raw); ok {
				o.WriteString(t)
			} else {
				o.WriteString(orig)
			}
		}
		set, orig, raw = "", "", nil
	}
	at := 0
	for _, m := range word.FindAllStringSubmatchIndex(s, -1) {
		if m[0] > at {
			flush()
			o.WriteString(s[at:m[0]])
		}
		cs, _, _ := strings.Cut(s[m[2]:m[3]], "*")
		body := s[m[6]:m[7]]
		if !strings.EqualFold(cs, set) {
			flush()
			set = cs
		}
		orig += s[m[0]:m[1]]
		if strings.EqualFold(s[m[4]:m[5]], "b") {
			raw = append(raw, unbase64([]byte(body))...)
		} else {
			q, _ := io.ReadAll(quotedprintable.NewReader(strings.NewReader(strings.ReplaceAll(body, "_", "=20"))))
			raw = append(raw, q...)
		}
		at = m[1]
	}
	flush()
	o.WriteString(s[at:])
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, o.String())
}

type Address struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

var loose = regexp.MustCompile(`[^\s<>",;:()]+@[^\s<>",;:()]+`)

var run = regexp.MustCompile(`^=\?[^?\s]+\?[bBqQ]\?[^?]*\?=(\s+=\?[^?\s]+\?[bBqQ]\?[^?]*\?=)*`)

// quoteWords puts quotes around encoded names, so that signs inside them that don't belong there, and character sets only
// the page knows, don't stop the line from being read.
func quoteWords(s string) string {
	if !strings.Contains(s, "=?") {
		return s
	}
	var o strings.Builder
	in := false
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && in && i+1 < len(s):
			o.WriteByte(s[i])
			i++
		case s[i] == '"':
			in = !in
		case !in && s[i] == '=':
			if w := run.FindString(s[i:]); w != "" {
				o.WriteString(`"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(w) + `"`)
				i += len(w) - 1
				continue
			}
		}
		o.WriteByte(s[i])
	}
	return o.String()
}

// Addresses reads a From, To or Cc line. Lines that break the rules still give their addresses.
func Addresses(s string) []Address {
	out := []Address{}
	if strings.TrimSpace(s) == "" {
		return out
	}
	if l, err := mail.ParseAddressList(quoteWords(s)); err == nil {
		for _, a := range l {
			out = append(out, Address{Words(a.Name), a.Address})
		}
		return out
	}
	at := 0
	for _, m := range loose.FindAllStringIndex(s, -1) {
		if m[0] < at {
			continue
		}
		name := strings.Trim(s[at:m[0]], " \t,;<\"'")
		out = append(out, Address{Words(name), s[m[0]:m[1]]})
		at = m[1]
		for at < len(s) && strings.IndexByte("> \t,;", s[at]) >= 0 {
			at++
		}
	}
	if len(out) == 0 {
		out = append(out, Address{Name: Words(s)})
	}
	return out
}

func Date(s string) time.Time {
	if t, err := mail.ParseDate(s); err == nil {
		return t
	}
	if i := strings.IndexByte(s, '('); i > 0 {
		if t, err := mail.ParseDate(strings.TrimSpace(s[:i])); err == nil {
			return t
		}
	}
	return time.Time{}
}

var msgID = regexp.MustCompile(`<[^<>\s]+>`)

// IDs lists the message IDs in a line. The list is never nil, because the page expects a list.
func IDs(s string) []string { return append([]string{}, msgID.FindAllString(s, -1)...) }

func unbase64(b []byte) []byte {
	c := make([]byte, 0, len(b))
	for _, x := range b {
		if x >= 'A' && x <= 'Z' || x >= 'a' && x <= 'z' || x >= '0' && x <= '9' || x == '+' || x == '/' {
			c = append(c, x)
		}
	}
	if len(c)%4 == 1 {
		c = c[:len(c)-1]
	}
	o := make([]byte, base64.RawStdEncoding.DecodedLen(len(c)))
	n, _ := base64.RawStdEncoding.Decode(o, c)
	return o[:n]
}

// Transfer undoes a Content-Transfer-Encoding. What can be read before a mistake is kept.
func Transfer(enc string, b []byte) []byte {
	switch strings.ToLower(strings.TrimSpace(enc)) {
	case "base64":
		return unbase64(b)
	case "quoted-printable":
		r := quotedprintable.NewReader(bytes.NewReader(b))
		o, err := io.ReadAll(r)
		if err != nil {
			return looseQP(b)
		}
		return o
	}
	return b
}

func looseQP(b []byte) []byte {
	hex := func(c byte) int { return strings.IndexByte("0123456789ABCDEF", bytes.ToUpper([]byte{c})[0]) }
	var o []byte
	for i := 0; i < len(b); i++ {
		if b[i] != '=' {
			o = append(o, b[i])
			continue
		}
		if i+2 < len(b) && hex(b[i+1]) >= 0 && hex(b[i+2]) >= 0 {
			o = append(o, byte(hex(b[i+1])<<4|hex(b[i+2])))
			i += 2
		} else if i+1 < len(b) && b[i+1] == '\n' {
			i++
		} else if i+2 < len(b) && b[i+1] == '\r' && b[i+2] == '\n' {
			i += 2
		} else {
			o = append(o, '=')
		}
	}
	return o
}

type Part struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Size   int    `json:"size"`
	CID    string `json:"cid,omitempty"`
	Inline bool   `json:"inline"`
	data   []byte
}

const mostParts = 1000 // a message in more pieces than this is only trying to be slow

func (p Part) Data() []byte { return p.data }

// Raw is text in a character set only the page can read.
type Raw struct {
	Charset string `json:"charset"`
	Data    []byte `json:"data"`
}

type Message struct {
	From        []Address `json:"from"`
	ReplyTo     []Address `json:"replyTo"`
	To          []Address `json:"to"`
	Cc          []Address `json:"cc"`
	Bcc         []Address `json:"bcc"`
	Subject     string    `json:"subject"`
	Date        time.Time `json:"date"`
	ID          string    `json:"id"`
	InReplyTo   []string  `json:"inReplyTo"`
	References  []string  `json:"references"`
	Unsubscribe []string  `json:"unsubscribe"`
	OneClick    bool      `json:"oneClick"`
	Patch       string    `json:"patch,omitempty"` // an invitation to a Patch chat room
	Auth        string    `json:"auth,omitempty"`  // the receiving server's own checks
	Text        string    `json:"text"`
	HTML        string    `json:"html"`
	RawText     *Raw      `json:"rawText,omitempty"`
	RawHTML     *Raw      `json:"rawHtml,omitempty"`
	Parts       []Part    `json:"parts"`
	Locked      string    `json:"locked,omitempty"` // encrypted in a way we can't open: "OpenPGP" or "S/MIME"
	pieces      int
}

var angled = regexp.MustCompile(`<([^>]+)>`)

func Read(b []byte) *Message {
	h, body := Split(b)
	m := &Message{From: Addresses(h.Get("From")), ReplyTo: Addresses(h.Get("Reply-To")), To: Addresses(strings.Join(h["to"], ", ")), Cc: Addresses(strings.Join(h["cc"], ", ")), Bcc: Addresses(h.Get("Bcc")),
		Subject: Words(h.Get("Subject")), Date: Date(h.Get("Date")), ID: strings.TrimSpace(h.Get("Message-ID")), InReplyTo: IDs(h.Get("In-Reply-To")), References: IDs(h.Get("References")),
		Unsubscribe: []string{}, Patch: h.Get("X-Thistle-Patch"), Auth: h.Get("Authentication-Results"), Parts: []Part{}}
	for _, u := range angled.FindAllStringSubmatch(h.Get("List-Unsubscribe"), 6) {
		m.Unsubscribe = append(m.Unsubscribe, strings.TrimSpace(u[1]))
	}
	m.OneClick = strings.EqualFold(strings.TrimSpace(h.Get("List-Unsubscribe-Post")), "List-Unsubscribe=One-Click")
	m.walk(h, body, 0, false)
	if m.Locked == "" && strings.HasPrefix(strings.TrimSpace(m.Text), "-----BEGIN PGP MESSAGE-----") {
		m.Locked = "OpenPGP"
	}
	return m
}

func params(s string) (string, map[string]string) {
	t, p, err := stdmime.ParseMediaType(s)
	if err == nil {
		return t, p
	}
	// Broken lines: take what can be found
	f := strings.Split(s, ";")
	p = map[string]string{}
	for _, x := range f[1:] {
		if k, v, ok := strings.Cut(x, "="); ok {
			p[strings.ToLower(strings.TrimSpace(k))] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return strings.ToLower(strings.TrimSpace(f[0])), p
}

func fileName(s string) string { return tidyName(Words(s)) }

func tidyName(s string) string {
	s = strings.ReplaceAll(s, `\`, "/")
	s = path.Base(s)
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0x200e || r == 0x200f || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_' // direction marks can make "exe.pdf" out of a program
		}
		return r
	}, s)
	if s == "." || s == "_" {
		return ""
	}
	if r := []rune(s); len(r) > 150 {
		s = string(r[:100]) + "…" + string(r[len(r)-40:])
	}
	return s
}

func (m *Message) walk(h Header, body []byte, depth int, digest bool) {
	kind, ps := params(h.Get("Content-Type"))
	if kind == "" || !strings.Contains(kind, "/") {
		if kind = "text/plain"; digest {
			kind = "message/rfc822"
		}
	}
	if kind == "multipart/encrypted" {
		m.Locked = "OpenPGP"
	} else if strings.HasSuffix(kind, "/pkcs7-mime") || strings.HasSuffix(kind, "/x-pkcs7-mime") {
		if !strings.EqualFold(ps["smime-type"], "signed-data") {
			m.Locked = "S/MIME"
		}
	}
	if strings.HasPrefix(kind, "multipart/") && ps["boundary"] != "" && depth < 20 {
		for _, p := range pieces(body, ps["boundary"]) {
			if m.pieces++; m.pieces > mostParts {
				return
			}
			ph, pb := Split(p)
			m.walk(ph, pb, depth+1, kind == "multipart/digest")
		}
		return
	}
	disp, dp := params(h.Get("Content-Disposition"))
	name := dp["filename"]
	if name == "" {
		name = ps["name"]
	}
	if !strings.Contains(strings.ToLower(h.Get("Content-Disposition")+h.Get("Content-Type")), "name*") { // those written name*= are decoded already
		if u, err := url.PathUnescape(name); err == nil && strings.Contains(name, "%20") {
			name = u
		}
		name = Words(name)
	}
	data := Transfer(h.Get("Content-Transfer-Encoding"), body)
	if disp != "attachment" && name == "" && (kind == "text/plain" || kind == "text/html") {
		if kind == "text/html" {
			ps["charset"] = htmlSet(ps["charset"], data)
		}
		t, ok := Decode(ps["charset"], data)
		if kind == "text/html" {
			if !ok {
				if m.RawHTML == nil {
					m.RawHTML = &Raw{ps["charset"], data}
				}
			} else {
				m.HTML += t
			}
		} else if !ok {
			if m.RawText == nil {
				m.RawText = &Raw{ps["charset"], data}
			}
		} else {
			if ps["format"] == "flowed" {
				t = flowed(t, strings.EqualFold(ps["delsp"], "yes"))
			}
			if m.Text != "" {
				m.Text += "\n\n"
			}
			m.Text += t
		}
		return
	}
	if name = tidyName(name); name == "" {
		switch {
		case kind == "message/rfc822":
			name = "message.eml"
			if ih, _ := Split(data); ih.Get("Subject") != "" {
				if s := []rune(fileName(Words(ih.Get("Subject")))); len(s) > 0 {
					name = string(s[:old.Min(len(s), 60)]) + ".eml"
				}
			}
		case kind == "text/calendar":
			name = "invite.ics"
		default:
			name = "attachment"
			if e, _ := stdmime.ExtensionsByType(kind); len(e) > 0 {
				name += e[0]
			}
		}
	}
	if kind == "application/ms-tnef" || kind == "application/vnd.ms-tnef" || strings.EqualFold(name, "winmail.dat") {
		if in := tnef(data); len(in) > 0 {
			for _, p := range in {
				p.Index = len(m.Parts)
				if t := stdmime.TypeByExtension(strings.ToLower(filepath.Ext(p.Name))); t != "" {
					p.Type, _ = params(t)
				}
				m.Parts = append(m.Parts, p)
			}
			return
		}
	}
	m.Parts = append(m.Parts, Part{Index: len(m.Parts), Name: name, Type: kind, Size: len(data), CID: strings.Trim(h.Get("Content-ID"), "<> "), Inline: disp != "attachment" && h.Get("Content-ID") != "" && strings.HasPrefix(kind, "image/"), data: data})
}

// pieces cuts a multipart body at its boundary lines, closing line or not.
func pieces(b []byte, boundary string) [][]byte {
	var out [][]byte
	mark, start := []byte("--"+boundary), -1
	for at := 0; at < len(b); {
		end := bytes.IndexByte(b[at:], '\n')
		next := len(b)
		if end >= 0 {
			next = at + end + 1
		}
		line := bytes.TrimRight(b[at:next], " \t\r\n")
		if bytes.HasPrefix(line, mark) && (len(line) == len(mark) || string(line[len(mark):]) == "--") {
			if start >= 0 {
				out = append(out, bytes.TrimSuffix(bytes.TrimSuffix(b[start:at], []byte("\n")), []byte("\r")))
			}
			if start = next; len(line) > len(mark) {
				return out
			}
		}
		at = next
	}
	if start >= 0 && start < len(b) {
		out = append(out, b[start:])
	}
	return out
}

// flowed joins lines a mail program wrapped (RFC 3676).
func flowed(s string, del bool) string {
	var o strings.Builder
	depth, open := 0, false
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		d := 0
		for d < len(l) && l[d] == '>' {
			d++
		}
		t := strings.TrimPrefix(l[d:], " ")
		if open && d != depth || open && t == "-- " {
			o.WriteByte('\n')
			open = false
		}
		if !open && d > 0 {
			o.WriteString(strings.Repeat(">", d) + " ")
		}
		depth = d
		if strings.HasSuffix(t, " ") && t != "-- " {
			if del {
				t = t[:len(t)-1]
			}
			o.WriteString(t)
			open = true
		} else {
			o.WriteString(t + "\n")
			open = false
		}
	}
	return strings.TrimRight(o.String(), "\n")
}
