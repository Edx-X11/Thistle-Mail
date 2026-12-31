package engine

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
	"github.com/Edx-X11/Thistle-Mail/internal/old"
)

// ---- whole folders at once

const some = 500 // how many messages go in one command

func each(us []uint32, f func([]uint32) error) error {
	for len(us) > 0 {
		k := some
		if k > len(us) {
			k = len(us)
		}
		if err := f(us[:k]); err != nil {
			return err
		}
		us = us[k:]
	}
	return nil
}

// ReadAll marks everything in a folder as read, however far back it goes.
func (e *Engine) ReadAll(id, folder string) (int, error) {
	n := 0
	err := e.with(id, folder, false, func(c *imap.Client) error {
		us, _, err := c.Find(imap.ParseQuery("is:unread", time.Now()))
		if err != nil {
			return err
		}
		n = len(us)
		return each(us, func(us []uint32) error { return c.Flag(us, `\Seen`, true) })
	})
	if err == nil {
		e.edit(id, folder, func(c *cache) {
			for _, h := range c.Heads {
				h.Seen = true
			}
		})
	}
	return n, err
}

// Empty deletes everything in the bin or in junk for good. It won't do that to any other folder.
func (e *Engine) Empty(id, folder string) (int, error) {
	if folder == "" || folder != e.role(id, "trash") && folder != e.role(id, "junk") {
		return 0, errors.New("only the bin and junk can be emptied")
	}
	n := 0
	err := e.with(id, folder, false, func(c *imap.Client) error {
		us, _, err := c.Find(imap.Query{})
		if err != nil {
			return err
		}
		n = len(us)
		return each(us, c.Delete)
	})
	if err == nil {
		e.edit(id, folder, func(c *cache) { c.Heads, c.Exists = map[uint32]*Head{}, 0 })
	}
	return n, err
}

func (e *Engine) own(id, folder string) (*imap.Folder, error) {
	fs, err := e.Folders(id, true)
	if err != nil {
		return nil, err
	}
	for _, f := range fs {
		if f.Name == folder {
			if f.Role != "" || strings.EqualFold(f.Name, "INBOX") {
				return nil, errors.New("your provider needs that folder")
			}
			return &f, nil
		}
	}
	return nil, errors.New("that folder isn't there any more")
}

// cut tells a connection that broke from a server that said no. After one, only looking shows what happened.
func cut(err error) bool {
	var no *imap.Error
	return !errors.As(err, &no) || no.Status == "BYE"
}

// there says whether the server has the folder. When it can't be asked, it says yes, so nothing is taken for done.
func (e *Engine) there(id, folder string) bool {
	fs, err := e.Folders(id, true)
	if err != nil {
		return true
	}
	for _, f := range fs {
		if f.Name == folder {
			return true
		}
	}
	return false
}

// vacant looks on a connection of its own, which is gone again before the folder is.
func (e *Engine) vacant(id, folder string) bool {
	c, err := e.alone(e.life, id, folder)
	if err != nil {
		return false
	}
	defer c.Close()
	return c.Box.Exists == 0
}

// Rename gives a folder another name, in the same place.
func (e *Engine) Rename(id, folder, name string) (string, error) {
	f, err := e.own(id, folder)
	if err != nil {
		return "", err
	}
	if name = strings.TrimSpace(name); name == "" || len(name) > 200 || strings.ContainsAny(name, "\r\n*%\"\\") || f.Sep != "" && strings.Contains(name, f.Sep) {
		return "", errors.New("that name won't work for a folder")
	}
	to := imap.EncodeName(name)
	if i := strings.LastIndex(folder, f.Sep); f.Sep != "" && i >= 0 {
		to = folder[:i+len(f.Sep)] + to
	}
	err = e.with(id, "", true, func(c *imap.Client) error {
		c.Selected = "" // some servers won't rename the one that's open
		return c.Rename(folder, to)
	})
	if err != nil && !(cut(err) && e.there(id, to) && !e.there(id, folder)) {
		return "", err
	}
	_, err = e.Folders(id, true)
	e.tell("folders", id)
	return to, err
}

// RemoveFolder takes a folder away. What was in it goes to the bin first.
func (e *Engine) RemoveFolder(id, folder string) (int, error) {
	f, err := e.own(id, folder)
	if err != nil {
		return 0, err
	}
	fs, _ := e.Folders(id, false)
	for _, x := range fs {
		if f.Sep != "" && strings.HasPrefix(x.Name, folder+f.Sep) {
			return 0, errors.New("there are folders inside this one. Remove those first")
		}
	}
	bin := e.role(id, "trash")
	n := 0
	err = e.with(id, folder, true, func(c *imap.Client) error {
		us, _, err := c.Find(imap.Query{})
		if err != nil {
			return err
		}
		if n = len(us); n > 0 && bin == "" {
			return errors.New("there's no bin to put its messages in. Move them somewhere first")
		}
		if err := each(us, func(us []uint32) error { return c.Move(us, bin) }); err != nil {
			return err
		}
		// leave it, and make sure nothing arrived meanwhile
		if err := c.Select(folder); err != nil {
			return err
		}
		if c.Box.Exists > 0 {
			return errors.New("something is still in there, so it was kept")
		}
		if err := c.Select("INBOX"); err != nil {
			return err
		}
		return c.RemoveFolder(folder)
	})
	if err != nil && cut(err) && e.there(id, folder) && e.vacant(id, folder) { // it's empty by now, so asking again does no harm
		err = e.with(id, "", true, func(c *imap.Client) error { return c.RemoveFolder(folder) })
	}
	if err != nil && !(cut(err) && !e.there(id, folder)) {
		return 0, err
	}
	_, err = e.Folders(id, true)
	e.tell("folders", id)
	return n, err
}

// ---- mbox, the plain file every mail program knows (RFC 4155, with quoted From lines)

func (e *Engine) alone(ctx context.Context, id, folder string) (*imap.Client, error) { // a connection of its own, so the rest goes on
	a, err := e.account(id)
	if err != nil {
		return nil, err
	}
	if a.Sign == "web" {
		return nil, errors.New("this one opens on its own site")
	}
	c, err := e.dial(ctx, a)
	if err != nil {
		return nil, friendly(err, a.IMAP.Host, "incoming")
	}
	if err := c.Select(folder); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

var fromLine = regexp.MustCompile(`(?m)^(>*From )`)

// Export writes every message in a folder, oldest first. begin runs once it's sure to work.
func (e *Engine) Export(ctx context.Context, id, folder string, w io.Writer, begin func()) (int, error) {
	c, err := e.alone(ctx, id, folder)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	us, _, err := c.Find(imap.Query{})
	if err != nil {
		return 0, err
	}
	begin()
	n := 0
	for len(us) > 0 {
		k := 0 // as many as come to about 8 MB, so memory stays small
		items, err := c.Fetch(imap.Set(us[:old.Min(len(us), 200)]), "(UID RFC822.SIZE)", true)
		if err != nil {
			return n, err
		}
		size, sum := map[uint32]uint32{}, uint32(0)
		for _, it := range items {
			size[it.UID] = it.Size
		}
		for k < len(us) && k < 200 && (k == 0 || sum+size[us[k]] < 8<<20) {
			sum += size[us[k]]
			k++
		}
		its, err := c.Fetch(imap.Set(us[:k]), "(UID FLAGS INTERNALDATE BODY.PEEK[])", true)
		if err != nil {
			return n, err
		}
		us = us[k:]
		for _, it := range its {
			raw, ok := it.Body[""]
			if !ok || it.UID == 0 {
				continue
			}
			if err := toMbox(w, []byte(raw), it.Flags, it.Date); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

func toMbox(w io.Writer, raw []byte, flags []string, at time.Time) error {
	h, _ := mime.Split(raw)
	who := "MAILER-DAEMON"
	if f := mime.Addresses(h.Get("From")); len(f) > 0 && !strings.ContainsAny(f[0].Email, " \t\r\n") && f[0].Email != "" {
		who = f[0].Email
	}
	st, xst := "O", ""
	for _, f := range flags {
		switch strings.ToLower(f) {
		case `\seen`:
			st = "RO"
		case `\flagged`:
			xst += "F"
		case `\answered`:
			xst += "A"
		}
	}
	var b bytes.Buffer
	b.WriteString("From " + who + " " + at.UTC().Format("Mon Jan _2 15:04:05 2006") + "\nStatus: " + st + "\n")
	if xst != "" {
		b.WriteString("X-Status: " + xst + "\n")
	}
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	b.Write(fromLine.ReplaceAll(raw, []byte(">$1")))
	if !bytes.HasSuffix(raw, []byte("\n")) {
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	_, err := w.Write(b.Bytes())
	return err
}

// Brought says how an import went.
type Brought struct {
	Added   int `json:"added"`
	Here    int `json:"here"`    // there already
	Refused int `json:"refused"` // too big, or damaged
}

const biggestMail = 60 << 20

// Import puts the messages of an mbox file, or a single .eml, in a folder. Ones that are there already are left out,
// so an import that broke off can simply be started again.
func (e *Engine) Import(ctx context.Context, id, folder string, r io.Reader, tell func(Brought)) (Brought, error) {
	var b Brought
	c, err := e.alone(ctx, id, folder)
	if err != nil {
		return b, err
	}
	defer c.Close()
	have := map[string]bool{}
	us, _, err := c.Find(imap.Query{})
	if err != nil {
		return b, err
	}
	if err := each(us, func(us []uint32) error {
		its, err := c.Fetch(imap.Set(us), "(UID BODY.PEEK[HEADER.FIELDS (MESSAGE-ID)])", true)
		for _, it := range its {
			h, _ := mime.Split([]byte(it.Body["HEADER"]))
			have[strings.TrimSpace(h.Get("Message-ID"))] = true
		}
		return err
	}); err != nil {
		return b, err
	}
	last := time.Now()
	err = fromMbox(r, func(raw []byte, flags []string, at time.Time) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if raw == nil {
			b.Refused++
			return nil
		}
		h, _ := mime.Split(raw)
		mid := strings.TrimSpace(h.Get("Message-ID"))
		if mid != "" && have[mid] {
			b.Here++
			return nil
		}
		if d := mime.Date(h.Get("Date")); at.IsZero() {
			at = d
		}
		if at.Year() < 1970 || at.After(time.Now().Add(24*time.Hour)) {
			at = time.Time{}
		}
		if _, err := c.Append(folder, strings.Join(flags, " "), at, raw); err != nil {
			var no *imap.Error
			if errors.As(err, &no) && no.Status != "BYE" && !strings.Contains(strings.ToUpper(no.Text), "QUOTA") {
				b.Refused++
				return nil
			}
			return err
		}
		have[mid] = true
		b.Added++
		if time.Since(last) > time.Second {
			last = time.Now()
			tell(b)
		}
		return nil
	})
	return b, err
}

var quotedFrom = regexp.MustCompile(`(?m)^>(>*From )`)

// fromMbox hands over one message after another. raw is nil for one that can't be used.
func fromMbox(r io.Reader, f func(raw []byte, flags []string, at time.Time) error) error {
	br := bufio.NewReaderSize(r, 1<<16)
	if p, _ := br.Peek(3); bytes.Equal(p, []byte("\xef\xbb\xbf")) {
		br.Discard(3)
	}
	p, err := br.Peek(5)
	if len(p) == 0 {
		return errors.New("that file is empty")
	}
	if string(p) != "From " { // one message by itself
		b, err := io.ReadAll(io.LimitReader(br, biggestMail+1))
		if err != nil {
			return err
		}
		h, _ := mime.Split(b)
		if h.Get("From") == "" && h.Get("Date") == "" && h.Get("Subject") == "" {
			return errors.New("that isn't an mbox file or a message")
		}
		if len(b) > biggestMail {
			return f(nil, nil, time.Time{})
		}
		return f(crlf(b), []string{`\Seen`}, time.Time{})
	}
	var m bytes.Buffer
	var at time.Time
	big, open, blank := false, false, true
	done := func() error {
		if !open {
			return nil
		}
		raw := bytes.TrimSuffix(m.Bytes(), []byte("\n"))
		if big || len(bytes.TrimSpace(raw)) == 0 || bytes.IndexByte(raw, 0) >= 0 {
			return f(nil, nil, at)
		}
		raw, flags := status(quotedFrom.ReplaceAll(raw, []byte("$1")))
		return f(crlf(raw), flags, at)
	}
	for {
		l, e := br.ReadSlice('\n')
		if len(l) > 0 {
			whole := bytes.HasSuffix(l, []byte("\n"))
			t := bytes.TrimRight(l, "\r\n")
			if blank && bytes.HasPrefix(l, []byte("From ")) {
				if err := done(); err != nil {
					return err
				}
				m.Reset()
				at, big, open, blank = stamp(string(t)), false, true, false
				for !whole && e == bufio.ErrBufferFull { // an absurdly long From line
					l, e = br.ReadSlice('\n')
					whole = bytes.HasSuffix(l, []byte("\n"))
				}
			} else {
				if m.Len()+len(l) > biggestMail {
					big = true
					m.Reset()
				}
				if !big {
					if whole {
						m.Write(t)
						m.WriteByte('\n')
					} else {
						m.Write(l)
					}
				}
				blank = whole && len(t) == 0
			}
		}
		if e == bufio.ErrBufferFull {
			blank = false
			continue
		}
		if e == io.EOF {
			return done()
		}
		if e != nil {
			err = e
			return err
		}
	}
}

// stamp reads the date at the end of a From line, which comes in a few shapes.
func stamp(l string) time.Time {
	f := strings.Fields(l)
	for _, x := range []struct {
		n int
		f string
	}{{5, "Mon Jan 2 15:04:05 2006"}, {6, "Mon Jan 2 15:04:05 2006 -0700"}, {6, "Mon Jan 2 15:04:05 -0700 2006"}, {6, "Mon Jan 2 15:04:05 MST 2006"}} {
		if len(f) > x.n {
			if t, err := time.Parse(x.f, strings.Join(f[len(f)-x.n:], " ")); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

// status takes out the lines mail programs add to say what's been read, and Gmail's labels say the same thing.
func status(raw []byte) ([]byte, []string) {
	end := bytes.Index(raw, []byte("\n\n"))
	if end < 0 {
		end = len(raw)
	}
	seen, known, star, answered := false, false, false, false
	var keep [][]byte
	for _, l := range bytes.Split(raw[:end], []byte("\n")) {
		k, v, ok := bytes.Cut(l, []byte(":"))
		if ok {
			switch s := string(v); strings.ToLower(string(k)) {
			case "status":
				seen, known = strings.Contains(s, "R"), true
				continue
			case "x-status":
				star, answered = strings.Contains(s, "F"), strings.Contains(s, "A")
				continue
			case "x-gmail-labels":
				seen, known = !strings.Contains(s, "Unread"), true
				star = star || strings.Contains(s, "Starred")
			}
		}
		keep = append(keep, l)
	}
	flags := []string{}
	if seen || !known {
		flags = append(flags, `\Seen`)
	}
	if star {
		flags = append(flags, `\Flagged`)
	}
	if answered {
		flags = append(flags, `\Answered`)
	}
	return append(bytes.Join(keep, []byte("\n")), raw[end:]...), flags
}

func crlf(b []byte) []byte {
	return bytes.ReplaceAll(bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
}
