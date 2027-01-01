package mime

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	stdmime "mime"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"time"
)

type File struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Data []byte `json:"data"`
	CID  string `json:"cid,omitempty"`
}

type Draft struct {
	From       Address   `json:"from"`
	To         []Address `json:"to"`
	Cc         []Address `json:"cc"`
	Bcc        []Address `json:"bcc"`
	Subject    string    `json:"subject"`
	Text       string    `json:"text"`
	HTML       string    `json:"html"`
	Files      []File    `json:"files"`
	InReplyTo  string    `json:"inReplyTo"`
	References []string  `json:"references"`
	Patch      string    `json:"patch"`
	ID         string    `json:"id"`
	Calendar   string    `json:"calendar,omitempty"` // an invitation, or the answer to one
	Method     string    `json:"method,omitempty"`
}

func random() string { b := make([]byte, 16); rand.Read(b); return hex.EncodeToString(b) }

func oneLine(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s))
}

// Check makes sure an address is one plain address, so nothing can be slipped into the message through it.
func Check(e string) error {
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || strings.ContainsAny(e, "\r\n<> ") {
		return errors.New("“" + oneLine(e) + "” isn't an email address")
	}
	return nil
}

func list(as []Address) string {
	s := make([]string, len(as))
	for i, a := range as {
		s[i] = (&mail.Address{Address: a.Email}).String()
		if n := oneLine(a.Name); pack(n) {
			s[i] = encode(n) + " " + s[i]
		} else if n != "" {
			s[i] = (&mail.Address{Name: n, Address: a.Email}).String()
		}
	}
	return strings.Join(s, ",\r\n ")
}

func field(b *bytes.Buffer, k, v string) {
	if v != "" {
		b.WriteString(k + ": " + v + "\r\n")
	}
}

func fold(s string) string {
	if s = oneLine(s); pack(s) {
		return encode(s)
	}
	return s
}

// pack says whether a line has to be encoded: for its letters, its length, or because it looks as if it already were.
func pack(s string) bool {
	return len(s) > 300 || strings.Contains(s, "=?") || strings.IndexFunc(s, func(r rune) bool { return r >= 0x7f }) >= 0
}

// encode writes a line as encoded words, each short enough and none with a letter cut in half. Mostly plain text stays
// readable in programs that don't decode it.
func encode(s string) string {
	plain := 0
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x80 && safe(c) || c == ' ' {
			plain++
		}
	}
	q := plain*3 > len(s)*2
	var out []string
	var w strings.Builder
	n := 0
	end := func() {
		if n > 0 && q {
			out = append(out, "=?utf-8?q?"+w.String()+"?=")
		} else if n > 0 {
			out = append(out, "=?utf-8?b?"+base64.StdEncoding.EncodeToString([]byte(w.String()))+"?=")
		}
		w.Reset()
		n = 0
	}
	for _, r := range strings.ToValidUTF8(s, "\ufffd") {
		b := string(r)
		if q && r == ' ' {
			b = "_"
		} else if q && (r >= 0x80 || !safe(byte(r))) {
			b = ""
			for _, c := range []byte(string(r)) {
				b += fmt.Sprintf("=%02X", c)
			}
		}
		if most := 60; q && n+len(b) > most || !q && n+len(b) > most*3/4 {
			end()
		}
		w.WriteString(b)
		n += len(b)
	}
	end()
	return strings.Join(out, "\r\n ")
}

// safe letters can stand in an encoded name as they are.
func safe(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || strings.IndexByte("!*+-/", c) >= 0
}

// Everyone lists who a message goes to, each once.
func (d *Draft) Everyone() []string {
	seen, out := map[string]bool{}, []string{}
	for _, l := range [][]Address{d.To, d.Cc, d.Bcc} {
		for _, a := range l {
			if k := strings.ToLower(a.Email); !seen[k] {
				seen[k] = true
				out = append(out, a.Email)
			}
		}
	}
	return out
}

// Write makes the message. Bcc only goes in when it's for the Drafts folder.
func (d *Draft) Write(keepBcc bool) ([]byte, error) {
	for _, e := range append(d.Everyone(), d.From.Email) {
		if err := Check(e); err != nil {
			return nil, err
		}
	}
	if d.Calendar != "" && d.Method != "REQUEST" && d.Method != "REPLY" && d.Method != "CANCEL" {
		return nil, errors.New("that isn't a kind of invitation")
	}
	if d.ID == "" {
		d.ID = "<" + random() + "@" + d.From.Email[strings.LastIndexByte(d.From.Email, '@')+1:] + ">"
	}
	var b bytes.Buffer
	field(&b, "Date", time.Now().Format("Mon, 02 Jan 2006 15:04:05 -0700"))
	field(&b, "From", list([]Address{d.From}))
	field(&b, "To", list(d.To))
	field(&b, "Cc", list(d.Cc))
	if keepBcc {
		field(&b, "Bcc", list(d.Bcc))
	}
	field(&b, "Subject", fold(d.Subject))
	field(&b, "Message-ID", d.ID)
	if ids := IDs(d.InReplyTo); len(ids) > 0 {
		field(&b, "In-Reply-To", ids[0])
	}
	if refs := IDs(strings.Join(d.References, " ")); len(refs) > 0 {
		if len(refs) > 20 {
			refs = append(refs[:1:1], refs[len(refs)-19:]...)
		}
		field(&b, "References", strings.Join(refs, "\r\n "))
	}
	if d.Patch != "" {
		field(&b, "X-Thistle-Patch", fold(d.Patch))
	}
	b.WriteString("MIME-Version: 1.0\r\n")

	var inline, files []File
	for _, f := range d.Files {
		if f.CID != "" && d.HTML != "" {
			inline = append(inline, f)
		} else {
			files = append(files, f)
		}
	}
	body := func(b *bytes.Buffer) {
		text := func(b *bytes.Buffer) { leaf(b, "text/plain", d.Text) }
		html := func(b *bytes.Buffer) { leaf(b, "text/html", d.HTML) }
		if d.HTML == "" && d.Calendar == "" {
			text(b)
			return
		}
		rich := html
		if len(inline) > 0 {
			rich = func(b *bytes.Buffer) { multi(b, "related", append([]func(*bytes.Buffer){html}, attach(inline)...)) }
		}
		kinds := []func(*bytes.Buffer){text}
		if d.HTML != "" {
			kinds = append(kinds, rich)
		}
		if d.Calendar != "" { // last, as the richest, which is where other programs look for it
			kinds = append(kinds, func(b *bytes.Buffer) { leaf(b, "text/calendar; method="+d.Method, d.Calendar) })
		}
		multi(b, "alternative", kinds)
	}
	if len(files) > 0 {
		multi(&b, "mixed", append([]func(*bytes.Buffer){body}, attach(files)...))
	} else {
		body(&b)
	}
	return b.Bytes(), nil
}

func multi(b *bytes.Buffer, kind string, parts []func(*bytes.Buffer)) {
	mark := "thistle-" + random()
	b.WriteString("Content-Type: multipart/" + kind + "; boundary=\"" + mark + "\"\r\n\r\n")
	for _, p := range parts {
		b.WriteString("--" + mark + "\r\n")
		p(b)
		b.WriteString("\r\n")
	}
	b.WriteString("--" + mark + "--\r\n")
}

func leaf(b *bytes.Buffer, kind, s string) {
	b.WriteString("Content-Type: " + kind + "; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	w := quotedprintable.NewWriter(b)
	w.Write([]byte(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")))
	w.Close()
}

// filename is always in quotes: some programs trip over a bare one with an apostrophe in it.
func filename(s string) string {
	if s == "" {
		return ""
	}
	if !pack(s) && !strings.Contains(s, "%") { // a name with %20 in it would be taken for a web address
		return ";\r\n filename=\"" + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	var lines []string
	l := "utf-8''"
	for _, c := range []byte(s) {
		if len(l) > 60 {
			lines, l = append(lines, l), ""
		}
		if c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || strings.IndexByte(".-_", c) >= 0 {
			l += string(rune(c))
		} else {
			l += fmt.Sprintf("%%%02X", c)
		}
	}
	lines = append(lines, l)
	if len(lines) == 1 {
		return ";\r\n filename*=" + l
	}
	out := ""
	for i, l := range lines {
		out += fmt.Sprintf(";\r\n filename*%d*=%s", i, l)
	}
	return out
}

func attach(fs []File) (out []func(*bytes.Buffer)) {
	for _, f := range fs {
		f := f // each attachment its own, in older Go too
		out = append(out, func(b *bytes.Buffer) {
			kind, _, err := stdmime.ParseMediaType(f.Type)
			if err != nil || strings.HasPrefix(kind, "multipart/") || kind == "message/rfc822" { // those can't be base64
				kind = "application/octet-stream"
			}
			name, disp := oneLine(f.Name), "attachment"
			if f.CID != "" {
				disp = "inline"
			}
			if pack(name) { // for older programs, which look here
				kind += ";\r\n name=\"" + encode(name) + "\""
			}
			field(b, "Content-Type", kind)
			field(b, "Content-Disposition", disp+filename(name))
			if f.CID != "" {
				field(b, "Content-ID", "<"+strings.Trim(oneLine(f.CID), "<> ")+">")
			}
			b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
			s := base64.StdEncoding.EncodeToString(f.Data)
			for len(s) > 76 {
				b.WriteString(s[:76] + "\r\n")
				s = s[76:]
			}
			b.WriteString(s)
		})
	}
	return
}
