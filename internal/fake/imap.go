// Package fake is a small mail server for tests. It keeps everything in memory and listens on this computer only.
package fake

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/textproto"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/mime"
	"github.com/Edx-X11/Thistle-Mail/internal/old"
)

type Msg struct {
	UID   uint32
	Flags []string
	Date  time.Time
	Raw   []byte
}

type Box struct {
	Name, Role string
	Validity   uint32
	Next       uint32
	Msgs       []*Msg
}

type Server struct {
	User, Pass string
	Token      string // takes this through XOAUTH2, when set
	Plus       bool   // MOVE, UIDPLUS and IDLE
	ASCII      int    // like Microsoft, turns away searches for letters outside English: 1 at once, 2 after it has read the word
	IMAP, SMTP int    // ports
	mu         sync.Mutex
	Boxes      []*Box
	Sent       []Mail // what came in over SMTP
	Busy       string // when set, the answer to signing in and searching
	NoSMTP     bool   // like Microsoft, turns away everyone who wants to send
	FailSMTP   string // when set, the answer to DATA
	watch      map[chan bool]bool
	conf       *tls.Config
	ls         []net.Listener
	Log        func(string)
}

type Mail struct {
	From string
	To   []string
	Raw  []byte
}

func New(user, pass string, plus bool) (*Server, error) {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	t := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(48 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, t, t, &k.PublicKey, k)
	if err != nil {
		return nil, err
	}
	s := &Server{User: user, Pass: pass, Plus: plus, watch: map[chan bool]bool{}, conf: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: k}}}}
	for _, b := range [][2]string{{"INBOX", ""}, {"Sent", `\Sent`}, {"Drafts", `\Drafts`}, {"Trash", `\Trash`}, {"Junk", `\Junk`}, {"Archive", `\Archive`}, {"F&APY-hr", ""}} {
		s.Boxes = append(s.Boxes, &Box{Name: b[0], Role: b[1], Validity: 7, Next: 1})
	}
	for i, h := range []func(net.Conn){s.imap, s.smtp} {
		l, err := tls.Listen("tcp4", "127.0.0.1:0", s.conf)
		if err != nil {
			return nil, err
		}
		s.ls = append(s.ls, l)
		port := l.Addr().(*net.TCPAddr).Port
		if i == 0 {
			s.IMAP = port
		} else {
			s.SMTP = port
		}
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				go func() { defer c.Close(); h(c) }()
			}
		}()
	}
	return s, nil
}

func (s *Server) Close() {
	for _, l := range s.ls {
		l.Close()
	}
}

func (s *Server) box(n string) *Box {
	for _, b := range s.Boxes {
		if b.Name == n {
			return b
		}
	}
	return nil
}

// Tire makes the server too busy to sign anyone in or search, until it's called with nothing.
func (s *Server) Tire(answer string) { s.mu.Lock(); s.Busy = answer; s.mu.Unlock() }

// Put drops a message into a folder and tells everyone who's waiting.
func (s *Server) Put(box string, raw []byte, at time.Time, flags ...string) uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.put(s.box(box), raw, at, flags)
}
func (s *Server) put(b *Box, raw []byte, at time.Time, flags []string) uint32 {
	raw = bytes.ReplaceAll(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
	m := &Msg{b.Next, flags, at, raw}
	b.Next++
	b.Msgs = append(b.Msgs, m)
	for c := range s.watch {
		select {
		case c <- true:
		default:
		}
	}
	return m.UID
}

// Look gives a copy of a folder's messages.
// Renumber gives every message in a folder a new number, as servers do after a repair.
func (s *Server) Renumber(box string) {
	s.mu.Lock()
	b := s.box(box)
	b.Validity++
	for i, m := range b.Msgs {
		m.UID = uint32(len(b.Msgs) - i)
	}
	slices.SortFunc(b.Msgs, func(a, b *Msg) int { return int(a.UID) - int(b.UID) })
	s.mu.Unlock()
}

func (s *Server) Look(box string) []Msg {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Msg
	if b := s.box(box); b != nil {
		for _, m := range b.Msgs {
			c := *m
			c.Flags = slices.Clone(m.Flags)
			out = append(out, c)
		}
	}
	return out
}
func (s *Server) Outgoing() []Mail { s.mu.Lock(); defer s.mu.Unlock(); return slices.Clone(s.Sent) }

func q(s string) string {
	if s == "" {
		return "NIL"
	}
	return fmt.Sprintf("{%d}\r\n%s", len(s), s) // literals everywhere, to keep the client honest
}

func structure(raw []byte) string {
	h, body := mime.Split(raw)
	ct := h.Get("Content-Type")
	if ct == "" {
		ct = "text/plain"
	}
	kind, rest, _ := strings.Cut(ct, ";")
	main, sub, _ := strings.Cut(strings.ToLower(strings.TrimSpace(kind)), "/")
	param := func(k string) string {
		if m := regexp.MustCompile(`(?i)` + k + `="?([^";]+)"?`).FindStringSubmatch(rest); m != nil {
			return m[1]
		}
		return ""
	}
	if main == "multipart" {
		o := "("
		for _, p := range split(body, param("boundary")) {
			o += structure(p)
		}
		return o + ` "` + sub + `" ("BOUNDARY" "x") NIL NIL NIL)`
	}
	ps := "NIL"
	if c := param("charset"); c != "" {
		ps = `("CHARSET" ` + q(c) + `)`
	} else if n := param("name"); n != "" {
		ps = `("NAME" ` + q(n) + `)`
	}
	enc := h.Get("Content-Transfer-Encoding")
	if enc == "" {
		enc = "7BIT"
	}
	lines, disp := "", "NIL"
	if main == "text" {
		lines = " 1"
	}
	if d := h.Get("Content-Disposition"); strings.HasPrefix(d, "attachment") {
		disp = `("ATTACHMENT" ("FILENAME" "x"))`
	}
	return fmt.Sprintf(`("%s" "%s" %s %s NIL "%s" %d%s NIL %s NIL NIL)`, main, sub, ps, q(h.Get("Content-ID")), enc, len(body), lines, disp)
}

func split(b []byte, boundary string) [][]byte {
	ps := bytes.Split(append([]byte("\r\n"), b...), []byte("\r\n--"+boundary))
	var out [][]byte
	for _, p := range ps[1:] {
		if bytes.HasPrefix(p, []byte("--")) {
			break
		}
		out = append(out, bytes.TrimPrefix(p, []byte("\r\n")))
	}
	return out
}

func section(raw []byte, sec string) []byte {
	for _, n := range strings.Split(sec, ".") {
		i, _ := strconv.Atoi(n)
		h, body := mime.Split(raw)
		if m := regexp.MustCompile(`(?i)multipart/.*boundary="?([^";]+)"?`).FindStringSubmatch(h.Get("Content-Type")); m != nil {
			ps := split(body, m[1])
			if i < 1 || i > len(ps) {
				return nil
			}
			raw = ps[i-1]
		}
	}
	_, body := mime.Split(raw)
	return body
}

var word = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|(\S+)`)

func args(s string) (out []string) {
	for _, m := range word.FindAllStringSubmatch(s, -1) {
		if m[2] != "" {
			out = append(out, m[2])
		} else {
			out = append(out, strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(m[1]))
		}
	}
	return
}

var peek = regexp.MustCompile(`BODY\.PEEK\[([^\]]*)\](?:<0\.(\d+)>)?`)

var literal = regexp.MustCompile(`\{(\d+)\}$`)

func matches(m *Msg, a []string) bool {
	x := mime.Read(m.Raw)
	h, _ := mime.Split(m.Raw)
	in := func(s, w string) bool { return strings.Contains(strings.ToLower(s), strings.ToLower(w)) }
	for i := 0; i < len(a); i++ {
		not := a[i] == "NOT"
		if not {
			i++
		}
		k, w := strings.ToUpper(a[i]), ""
		if k == "OR" && len(a) > i+6 { // only the kind that's used: OR HEADER name word HEADER name word
			one := func(name, w string) bool { return in(h.Get(name), w) }
			if (one(a[i+2], a[i+3]) || one(a[i+5], a[i+6])) == not {
				return false
			}
			i += 6
			continue
		}
		switch k {
		case "FROM", "TO", "CC", "SUBJECT", "TEXT", "LARGER", "SMALLER", "SENTBEFORE", "SENTSINCE", "CHARSET":
			i++
			w = a[i]
		}
		n, _ := strconv.Atoi(w)
		d, _ := time.Parse("02-Jan-2006", w)
		ok := true
		switch k {
		case "FROM", "TO", "CC", "SUBJECT":
			ok = in(mime.Words(h.Get(k)), w)
		case "TEXT":
			ok = in(x.Subject+x.Text+x.HTML+string(m.Raw), w)
		case "LARGER":
			ok = len(m.Raw) > n
		case "SMALLER":
			ok = len(m.Raw) < n
		case "SENTBEFORE":
			ok = m.Date.Before(d)
		case "SENTSINCE":
			ok = !m.Date.Before(d)
		case "SEEN":
			ok = slices.Contains(m.Flags, `\Seen`)
		case "UNSEEN":
			ok = !slices.Contains(m.Flags, `\Seen`)
		case "FLAGGED":
			ok = slices.Contains(m.Flags, `\Flagged`)
		case "ANSWERED":
			ok = slices.Contains(m.Flags, `\Answered`)
		case "DELETED":
			ok = slices.Contains(m.Flags, `\Deleted`)
		}
		if ok == not {
			return false
		}
	}
	return true
}

func (s *Server) imap(c net.Conn) {
	r, in, box, told := bufio.NewReader(c), false, (*Box)(nil), 0
	saw := uint32(0)
	say := func(f string, a ...any) { fmt.Fprintf(c, f+"\r\n", a...) }
	line := func() string { l, _ := r.ReadString('\n'); return strings.TrimRight(l, "\r\n") }
	say("* OK [CAPABILITY IMAP4rev1] Fake mail, for tests")
	for {
		l := line()
		if l == "" {
			return
		}
		tag, rest, _ := strings.Cut(l, " ")
		cmd, rest, _ := strings.Cut(rest, " ")
		cmd = strings.ToUpper(cmd)
		if s.Log != nil && cmd != "LOGIN" && cmd != "AUTHENTICATE" {
			s.Log(cmd + " " + rest)
		}
		uid := cmd == "UID"
		if uid {
			cmd, rest, _ = strings.Cut(rest, " ")
			cmd = strings.ToUpper(cmd)
		}
		if !in && cmd != "CAPABILITY" && cmd != "LOGIN" && cmd != "AUTHENTICATE" && cmd != "LOGOUT" {
			say("%s NO Sign in first", tag)
			continue
		}
		pick := func(set string) (out []int) {
			for _, p := range strings.Split(set, ",") {
				a, b, ranged := strings.Cut(p, ":")
				lo, _ := strconv.Atoi(a)
				hi := lo
				if ranged && b == "*" {
					hi = 1 << 30
				} else if ranged {
					hi, _ = strconv.Atoi(b)
				}
				for i, m := range box.Msgs {
					n := i + 1
					if uid {
						n = int(m.UID)
					}
					if n >= lo && n <= hi {
						out = append(out, i)
					}
				}
			}
			return
		}
		drop := func(is []int) {
			slices.Sort(is)
			for k := len(is) - 1; k >= 0; k-- {
				box.Msgs = slices.Delete(box.Msgs, is[k], is[k]+1)
				say("* %d EXPUNGE", is[k]+1)
			}
		}
		s.mu.Lock()
		busy := s.Busy
		s.mu.Unlock()
		if busy != "" && (cmd == "LOGIN" || cmd == "AUTHENTICATE" || cmd == "SEARCH") {
			say("%s %s", tag, busy)
			continue
		}
		switch cmd {
		case "CAPABILITY":
			x := "IMAP4rev1 AUTH=PLAIN SPECIAL-USE"
			if s.Plus {
				x += " IDLE MOVE UIDPLUS LIST-EXTENDED"
			}
			say("* CAPABILITY %s", x)
		case "LOGIN", "AUTHENTICATE":
			u, p := "", ""
			if cmd == "LOGIN" {
				if a := args(rest); len(a) == 2 {
					u, p = a[0], a[1]
				}
			} else {
				say("+ ")
				b, _ := base64.StdEncoding.DecodeString(line())
				if strings.ToUpper(rest) == "XOAUTH2" {
					if in = s.token(b); !in {
						say("+ eyJzdGF0dXMiOiI0MDAifQ==")
						line()
						say("%s NO [AUTHENTICATIONFAILED] Invalid credentials", tag)
						continue
					}
					break
				}
				if f := strings.Split(string(b), "\x00"); len(f) == 3 {
					u, p = f[1], f[2]
				}
			}
			if in = u == s.User && p == s.Pass; !in {
				say("%s NO [AUTHENTICATIONFAILED] Invalid credentials", tag)
				continue
			}
		case "LOGOUT":
			say("* BYE See you")
			say("%s OK", tag)
			return
		case "LIST":
			s.mu.Lock()
			for _, b := range s.Boxes {
				say(`* LIST (\HasNoChildren %s) "/" "%s"`, b.Role, b.Name)
			}
			s.mu.Unlock()
		case "STATUS":
			s.mu.Lock()
			b := s.box(args(rest)[0])
			n := 0
			if b != nil {
				for _, m := range b.Msgs {
					if !slices.Contains(m.Flags, `\Seen`) {
						n++
					}
				}
				say(`* STATUS "%s" (UNSEEN %d)`, b.Name, n)
			}
			s.mu.Unlock()
		case "SELECT":
			s.mu.Lock()
			box = s.box(args(rest)[0])
			if box != nil {
				say("* FLAGS (\\Seen \\Flagged)\r\n* %d EXISTS\r\n* 0 RECENT\r\n* OK [UIDVALIDITY %d] fine", len(box.Msgs), box.Validity)
				told, saw = len(box.Msgs), box.Next
			}
			s.mu.Unlock()
			if box == nil {
				say("%s NO No such folder", tag)
				continue
			}
		case "CREATE":
			s.mu.Lock()
			s.Boxes = append(s.Boxes, &Box{Name: args(rest)[0], Validity: 9, Next: 1})
			s.mu.Unlock()
		case "RENAME", "DELETE":
			a, rude := args(rest), false
			s.mu.Lock()
			t := s.box(a[0])
			if t != nil && cmd == "RENAME" {
				t.Name = a[1]
			} else if t != nil {
				rude = strings.HasPrefix(t.Name, "Rude")
				s.Boxes = slices.DeleteFunc(s.Boxes, func(b *Box) bool { return b == t })
			}
			s.mu.Unlock()
			if t == nil {
				say("%s NO No such folder", tag)
				continue
			}
			if rude { // does it, then hangs up without a word
				return
			}
		case "NOOP":
			if box != nil {
				s.mu.Lock()
				say("* %d EXISTS", len(box.Msgs))
				saw = box.Next
				s.mu.Unlock()
			}
		case "FETCH":
			set, what, _ := strings.Cut(rest, " ")
			s.mu.Lock()
			var b strings.Builder
			for _, i := range pick(set) {
				m := box.Msgs[i]
				o := fmt.Sprintf("UID %d", m.UID)
				if strings.Contains(what, "FLAGS") {
					o += " FLAGS (" + strings.Join(m.Flags, " ") + ")"
				}
				if strings.Contains(what, "INTERNALDATE") {
					o += ` INTERNALDATE "` + m.Date.Format("_2-Jan-2006 15:04:05 -0700") + `"`
				}
				if strings.Contains(what, "RFC822.SIZE") {
					o += fmt.Sprintf(" RFC822.SIZE %d", len(m.Raw))
				}
				if strings.Contains(what, "BODYSTRUCTURE") {
					o += " BODYSTRUCTURE " + structure(m.Raw)
				}
				if p := peek.FindStringSubmatch(what); p != nil {
					var d []byte
					switch {
					case p[1] == "":
						d = m.Raw
					case strings.HasPrefix(p[1], "HEADER"):
						d, _, _ = bytes.Cut(m.Raw, []byte("\r\n\r\n"))
						d = append(bytes.Clone(d), "\r\n\r\n"...)
					default:
						d = section(m.Raw, p[1])
					}
					end := ""
					if n, _ := strconv.Atoi(p[2]); n > 0 {
						end = "<0>"
						d = d[:old.Min(n, len(d))]
					}
					o += fmt.Sprintf(" BODY[%s]%s {%d}\r\n%s", p[1], end, len(d), d)
				}
				fmt.Fprintf(&b, "* %d FETCH (%s)\r\n", i+1, o)
			}
			s.mu.Unlock()
			io.WriteString(c, b.String())
		case "STORE":
			f := strings.SplitN(rest, " ", 3)
			s.mu.Lock()
			for _, i := range pick(f[0]) {
				m := box.Msgs[i]
				for _, x := range strings.Fields(strings.Trim(f[2], "()")) {
					m.Flags = slices.DeleteFunc(m.Flags, func(y string) bool { return y == x })
					if f[1][0] == '+' {
						m.Flags = append(m.Flags, x)
					}
				}
			}
			s.mu.Unlock()
		case "MOVE", "COPY":
			set, to, _ := strings.Cut(rest, " ")
			s.mu.Lock()
			t := s.box(args(to)[0])
			if t != nil {
				is := pick(set)
				for _, i := range is {
					s.put(t, box.Msgs[i].Raw, box.Msgs[i].Date, slices.Clone(box.Msgs[i].Flags))
				}
				if cmd == "MOVE" {
					drop(is)
				}
			}
			s.mu.Unlock()
			if t == nil {
				say("%s NO [TRYCREATE] No such folder", tag)
				continue
			}
		case "EXPUNGE":
			s.mu.Lock()
			if !uid {
				rest = "1:*"
			}
			drop(slices.DeleteFunc(pick(rest), func(i int) bool { return !slices.Contains(box.Msgs[i].Flags, `\Deleted`) }))
			s.mu.Unlock()
		case "SEARCH":
			const no = "%s NO [BADCHARSET (US-ASCII)] The specified charset is not supported."
			foreign := strings.HasPrefix(rest, "CHARSET")
			if foreign && s.ASCII == 1 {
				say(no, tag)
				continue
			}
			for literal.MatchString(rest) { // a word that couldn't be quoted, and what comes after it
				m := literal.FindStringSubmatch(rest)
				n, _ := strconv.Atoi(m[1])
				say("+ go on")
				b := make([]byte, n)
				io.ReadFull(r, b)
				rest = strings.TrimSuffix(rest, m[0]) + `"` + string(b) + `"` + line()
			}
			if foreign && s.ASCII == 2 {
				say(no, tag)
				continue
			}
			s.mu.Lock()
			o := "* SEARCH"
			for _, m := range box.Msgs {
				if m.UID < saw && matches(m, args(rest)) { // like Dovecot, a search leaves out what this connection hasn't been told about
					o += fmt.Sprintf(" %d", m.UID)
				}
			}
			s.mu.Unlock()
			say("%s", o)
		case "APPEND":
			i := strings.LastIndexByte(rest, '{')
			n, _ := strconv.Atoi(strings.Trim(rest[i:], "{}"))
			say("+ go on")
			b := make([]byte, n)
			io.ReadFull(r, b)
			line()
			a, fl, _ := strings.Cut(rest[:i], "(")
			at := time.Now()
			if x, d, ok := strings.Cut(fl, `"`); ok {
				fl = x
				at, _ = time.Parse("_2-Jan-2006 15:04:05 -0700", strings.Trim(d, `" `))
			}
			s.mu.Lock()
			t := s.box(args(a)[0])
			var u uint32
			if t != nil {
				u = s.put(t, b, at, strings.Fields(strings.Trim(fl, " ()")))
			}
			s.mu.Unlock()
			say("%s OK [APPENDUID 7 %d] kept", tag, u)
			continue
		case "IDLE":
			w := make(chan bool, 1)
			s.mu.Lock()
			s.watch[w] = true
			s.mu.Unlock()
			say("+ waiting")
			s.mu.Lock()
			if told != len(box.Msgs) {
				told = len(box.Msgs)
				say("* %d EXISTS", told)
			}
			s.mu.Unlock()
			done := make(chan bool)
			go func() { line(); close(done) }()
			for on := true; on; {
				select {
				case <-w:
					s.mu.Lock()
					told = len(box.Msgs)
					say("* %d EXISTS", told)
					s.mu.Unlock()
				case <-done:
					on = false
				}
			}
			s.mu.Lock()
			delete(s.watch, w)
			s.mu.Unlock()
		default:
			say("%s BAD What?", tag)
			continue
		}
		say("%s OK done", tag)
	}
}

func (s *Server) token(b []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Token != "" && string(b) == "user="+s.User+"\x01auth=Bearer "+s.Token+"\x01\x01"
}

// Renew changes the token that's taken.
func (s *Server) Renew(t string) { s.mu.Lock(); s.Token = t; s.mu.Unlock() }

func (s *Server) off() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.NoSMTP }

// Relabel gives folders other names, and stops marking what they're for.
func (s *Server) Relabel(names map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.Boxes {
		b.Role = ""
		if n := names[b.Name]; n != "" {
			b.Name = n
		}
	}
}

// Mute switches sending off and on.
func (s *Server) Mute(off bool) { s.mu.Lock(); s.NoSMTP = off; s.mu.Unlock() }

func (s *Server) smtp(c net.Conn) {
	t := textproto.NewConn(c)
	say := func(f string, a ...any) { t.PrintfLine(f, a...) }
	say("220 fake")
	in, m := false, Mail{}
	for {
		l, err := t.ReadLine()
		if err != nil {
			return
		}
		cmd := strings.ToUpper(l)
		switch {
		case strings.HasPrefix(cmd, "EHLO"):
			say("250-fake\r\n250-8BITMIME\r\n250 AUTH PLAIN LOGIN XOAUTH2")
		case strings.HasPrefix(cmd, "AUTH ") && s.off():
			say("535 5.7.139 Authentication unsuccessful, SmtpClientAuthentication is disabled for the Mailbox. Visit https://aka.ms/smtp_auth_disabled for more information.")
		case strings.HasPrefix(cmd, "AUTH PLAIN "):
			b, _ := base64.StdEncoding.DecodeString(l[11:])
			if in = string(b) == "\x00"+s.User+"\x00"+s.Pass; in {
				say("235 hello")
			} else {
				say("535 5.7.8 Username and password not accepted")
			}
		case strings.HasPrefix(cmd, "AUTH XOAUTH2 "):
			b, _ := base64.StdEncoding.DecodeString(l[13:])
			if in = s.token(b); in {
				say("235 hello")
			} else {
				say("535 5.7.8 Username and token not accepted")
			}
		case cmd == "QUIT":
			say("221 bye")
			return
		case !in:
			say("530 sign in first")
		case strings.HasPrefix(cmd, "MAIL FROM:"):
			m = Mail{From: strings.Trim(strings.Fields(l[10:])[0], "<>")}
			say("250 ok")
		case strings.HasPrefix(cmd, "RCPT TO:"):
			m.To = append(m.To, strings.Trim(l[8:], "<> "))
			say("250 ok")
		case cmd == "DATA":
			say("354 go on")
			m.Raw, err = t.ReadDotBytes()
			s.mu.Lock()
			bad := s.FailSMTP
			if bad == "" {
				s.Sent = append(s.Sent, m)
			}
			s.mu.Unlock()
			if bad != "" {
				say("%s", bad)
			} else {
				say("250 taken")
			}
		default:
			say("250 ok")
		}
	}
}
