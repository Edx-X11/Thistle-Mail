package engine

import (
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
	"github.com/Edx-X11/Thistle-Mail/internal/old"
)

// Head is a message as a list shows it.
type Head struct {
	Account     string         `json:"account"`
	Folder      string         `json:"folder"`
	UID         uint32         `json:"uid"`
	From        mime.Address   `json:"from"`
	To          []mime.Address `json:"to"`
	Subject     string         `json:"subject"`
	Date        time.Time      `json:"date"`
	Size        uint32         `json:"size"`
	Seen        bool           `json:"seen"`
	Starred     bool           `json:"starred"`
	Answered    bool           `json:"answered"`
	Attached    bool           `json:"attached"`
	List        string         `json:"list,omitempty"` // a mailing list or newsletter
	Unsubscribe bool           `json:"unsubscribe,omitempty"`
	ID          string         `json:"id"`
	Thread      string         `json:"thread"`
	Preview     string         `json:"preview"`
}

type cache struct {
	Validity uint32           `json:"validity"`
	Exists   uint32           `json:"exists"`
	Heads    map[uint32]*Head `json:"heads"`
}

func (e *Engine) cached(id, folder string) *cache {
	c := &cache{}
	if e.st.Get("heads/"+id+"/"+folder, c) != nil || c.Heads == nil {
		return &cache{Heads: map[uint32]*Head{}}
	}
	return c
}

const headFields = "BODY.PEEK[HEADER.FIELDS (DATE FROM TO SUBJECT MESSAGE-ID IN-REPLY-TO REFERENCES LIST-ID LIST-UNSUBSCRIBE)]"

func flags(h *Head, fl []string) {
	h.Seen, h.Starred, h.Answered = false, false, false
	for _, f := range fl {
		switch strings.ToLower(f) {
		case `\seen`:
			h.Seen = true
		case `\flagged`:
			h.Starred = true
		case `\answered`:
			h.Answered = true
		}
	}
}

// refresh brings the saved list for the open folder up to date with its newest n messages, and gives back the ones
// that arrived since last time.
func (e *Engine) refresh(c *imap.Client, id, folder string, n uint32) ([]Head, error) {
	e.cacheMu.Lock()
	was := e.cached(id, folder)
	e.cacheMu.Unlock()
	first := len(was.Heads) == 0 && was.Validity == 0
	if was.Validity != c.Box.UIDValidity { // the server renumbered everything
		was = &cache{Validity: c.Box.UIDValidity, Heads: map[uint32]*Head{}}
		first = true
	}
	n = old.Min(old.Max(n, uint32(len(was.Heads))), 5000) // a longer list someone has open stays that long
	var top uint32
	for u := range was.Heads {
		top = old.Max(top, u)
	}
	now := &cache{Validity: c.Box.UIDValidity, Exists: c.Box.Exists, Heads: map[uint32]*Head{}}
	var need []uint32
	if c.Box.Exists > 0 {
		from := uint32(1)
		if c.Box.Exists > n {
			from = c.Box.Exists - n + 1
		}
		items, err := c.Fetch(strconv.Itoa(int(from))+":*", "(UID FLAGS)", false)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			if it.UID == 0 || old.Contains(it.Flags, `\Deleted`) {
				continue // deleted, but the server hasn't cleared it away yet
			}
			if h := was.Heads[it.UID]; h != nil {
				flags(h, it.Flags)
				now.Heads[it.UID] = h
			} else {
				need = append(need, it.UID)
			}
		}
	}
	got, err := e.heads(c, id, folder, need)
	if err != nil {
		return nil, err
	}
	fresh := []Head{}
	for _, h := range got {
		now.Heads[h.UID] = h
		if !first && h.UID > top && !h.Seen {
			fresh = append(fresh, *h)
		}
	}
	e.cacheMu.Lock()
	defer e.cacheMu.Unlock()
	if err := e.life.Err(); err != nil { // closing: nobody would hear about the new ones, so leave them for next time
		return nil, err
	}
	return fresh, e.st.Put("heads/"+id+"/"+folder, now)
}

func (e *Engine) heads(c *imap.Client, id, folder string, uids []uint32) ([]*Head, error) {
	out := []*Head{}
	for len(uids) > 0 {
		k := old.Min(len(uids), 100)
		items, err := c.Fetch(imap.Set(uids[:k]), "(UID FLAGS INTERNALDATE RFC822.SIZE BODYSTRUCTURE "+headFields+")", true)
		if err != nil {
			return nil, err
		}
		uids = uids[k:]
		by, text := map[string][]uint32{}, map[uint32]imap.Text{}
		at := map[uint32]*Head{}
		for _, it := range items {
			if it.UID == 0 || it.Body["HEADER"] == "" && it.Structure == nil {
				continue // only a change of flags that came along
			}
			h, _ := mime.Split([]byte(it.Body["HEADER"]))
			t, attached := imap.Layout(it.Structure)
			x := &Head{Account: id, Folder: folder, UID: it.UID, To: mime.Addresses(h.Get("To")), Subject: mime.Words(h.Get("Subject")), Date: mime.Date(h.Get("Date")), Size: it.Size, Attached: attached, List: mime.Words(h.Get("List-ID")), Unsubscribe: h.Get("List-Unsubscribe") != "", ID: strings.TrimSpace(h.Get("Message-ID"))}
			if f := mime.Addresses(h.Get("From")); len(f) > 0 {
				x.From = f[0]
			}
			if x.Date.IsZero() || x.Date.After(it.Date.Add(24*time.Hour)) && !it.Date.IsZero() { // no date, or one from the future to stay on top
				x.Date = it.Date
			}
			if x.Thread = x.ID; len(mime.IDs(h.Get("References"))) > 0 {
				x.Thread = mime.IDs(h.Get("References"))[0]
			} else if r := mime.IDs(h.Get("In-Reply-To")); len(r) > 0 {
				x.Thread = r[0]
			}
			if x.Thread == "" {
				x.Thread = fmt.Sprintf("%s/%s/%d", id, folder, it.UID)
			}
			flags(x, it.Flags)
			out = append(out, x)
			at[it.UID] = x
			if t.Section != "" {
				by[t.Section] = append(by[t.Section], it.UID)
				text[it.UID] = t
			}
		}
		for sec, us := range by { // a taste of the text. Mail that can't be read this way just has no preview
			its, err := c.Fetch(imap.Set(us), "(UID BODY.PEEK["+sec+"]<0.1500>)", true)
			var no *imap.Error
			if errors.As(err, &no) {
				continue
			}
			if err != nil {
				return nil, err
			}
			for _, it := range its {
				if h := at[it.UID]; h != nil {
					h.Preview = taste(text[it.UID], it.Body[sec])
				}
			}
		}
	}
	return out, nil
}

func taste(t imap.Text, raw string) string {
	s, ok := mime.Decode(t.Charset, mime.Transfer(t.Encoding, []byte(raw)))
	if !ok {
		return ""
	}
	if t.Type == "html" {
		s = strip(s)
	}
	var keep []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" && l[0] != '>' {
			for _, w := range strings.Fields(l) {
				if !strings.Contains(w, "://") {
					keep = append(keep, w)
				}
			}
		}
	}
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case r == '\u034f' || r == '\u00ad' || r >= 0x200b && r <= 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2060 && r <= 0x2069 || r == 0xfeff || r == utf8.RuneError:
			return -1 // newsletters pad their previews with invisible letters
		case r < 0x20 || r == 0xa0:
			return ' '
		}
		return r
	}, strings.Join(keep, " "))), " ")
	if r := []rune(s); len(r) > 160 {
		s = string(r[:160])
	}
	return s
}

var breaks = regexp.MustCompile(`(?i)<(br|/p|/div|/h[1-6]|/li|/tr|/table|hr)\b[^>]*>`)
var gaps = regexp.MustCompile(`[ \t\r\x{a0}]+`)
var lines = regexp.MustCompile(` ?\n ?(\s*\n)?`)

// Plain turns an HTML message into text for a terminal.
func Plain(s string) string {
	s = breaks.ReplaceAllString(strings.ReplaceAll(s, "\n", " "), "\n$0")
	s = html.UnescapeString(strip(s))
	return strings.TrimSpace(lines.ReplaceAllString(gaps.ReplaceAllString(s, " "), "\n"))
}

// strip takes the tags out for a preview. The message itself is cleaned properly in the page.
func strip(s string) string {
	low := strings.ToLower(s)
	var o strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '<' {
			o.WriteByte(s[i])
			i++
			continue
		}
		skip := false
		for _, t := range []string{"style", "script", "head", "title"} {
			if len(low) == len(s) && strings.HasPrefix(low[i+1:], t) && i+1+len(t) < len(s) && strings.IndexByte("> \t\r\n", s[i+1+len(t)]) >= 0 {
				j := strings.Index(low[i:], "</"+t)
				if j < 0 {
					return o.String()
				}
				i += j
				skip = true
				break
			}
		}
		j := strings.IndexByte(s[i:], '>')
		if j < 0 {
			break
		}
		i += j + 1
		if !skip {
			o.WriteByte(' ')
		}
	}
	return strings.NewReplacer("&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&rsquo;", "’", "&zwnj;", "", "&shy;", "").Replace(o.String())
}

// Folders gives the saved list straight away when fresh is false.
func (e *Engine) Folders(id string, fresh bool) ([]imap.Folder, error) {
	fs := []imap.Folder{}
	if !fresh && e.st.Get("folders/"+id, &fs) == nil {
		return fs, nil
	}
	err := e.with(id, "", false, func(c *imap.Client) (err error) { fs, err = c.Folders(); return })
	if err != nil {
		return nil, err
	}
	return fs, e.st.Put("folders/"+id, fs)
}

func (e *Engine) role(id, role string) string {
	fs, _ := e.Folders(id, false)
	for _, f := range fs {
		if f.Role == role {
			return f.Name
		}
	}
	return ""
}

type List struct {
	Heads []Head `json:"heads"`
	More  bool   `json:"more"`
	Saved bool   `json:"saved"` // from this device, not checked with the server
}

func (e *Engine) List(id, folder string, n uint32, saved bool) (*List, error) {
	if n < 1 || n > 5000 {
		n = 60
	}
	if !saved {
		if err := e.with(id, folder, false, func(c *imap.Client) error {
			// open it again, so the count is right even if the server forgot to mention something
			if err := c.Select(folder); err != nil {
				return err
			}
			_, err := e.refresh(c, id, folder, n)
			return err
		}); err != nil {
			return nil, err
		}
	}
	e.cacheMu.Lock()
	c := e.cached(id, folder)
	e.cacheMu.Unlock()
	l := &List{Heads: []Head{}, Saved: saved}
	for _, h := range c.Heads {
		l.Heads = append(l.Heads, *h)
	}
	newest(l.Heads)
	l.More = int(c.Exists) > len(l.Heads)
	return l, nil
}

func newest(h []Head) {
	sort.Slice(h, func(i, j int) bool {
		if h[i].Date.Equal(h[j].Date) {
			return h[i].UID > h[j].UID
		}
		return h[i].Date.After(h[j].Date)
	})
}

// sift keeps the messages that match words the server couldn't look for: names, the subject and the start of the text.
func (e *Engine) sift(c *imap.Client, us []uint32, left imap.Words) ([]uint32, error) {
	out := []uint32{}
	for len(us) > 0 {
		k := old.Min(len(us), 100)
		its, err := c.Fetch(imap.Set(us[:k]), "(UID BODYSTRUCTURE BODY.PEEK[HEADER.FIELDS (FROM TO CC SUBJECT)])", true)
		if err != nil {
			return nil, err
		}
		us = us[k:]
		where, by := map[uint32]imap.Text{}, map[string][]uint32{}
		for _, it := range its {
			if t, _ := imap.Layout(it.Structure); it.UID != 0 && t.Section != "" {
				where[it.UID] = t
				by[t.Section] = append(by[t.Section], it.UID)
			}
		}
		texts := map[uint32]string{}
		var trouble error
		read := func() { // for all of them at once, the first time one needs it
			for sec, ids := range by {
				parts, err := c.Fetch(imap.Set(ids), "(UID BODY.PEEK["+sec+"]<0.16000>)", true)
				var no *imap.Error
				if err != nil && !errors.As(err, &no) {
					trouble = err
					return
				}
				for _, p := range parts {
					t := where[p.UID]
					s, ok := mime.Decode(t.Charset, mime.Transfer(t.Encoding, []byte(p.Body[sec])))
					if !ok {
						continue
					}
					if t.Type == "html" {
						s = strip(s)
					}
					texts[p.UID] = strings.Join(strings.Fields(s), " ")
				}
			}
			by = nil
		}
		for _, it := range its {
			raw, ok := it.Body["HEADER"]
			if it.UID == 0 || !ok {
				continue
			}
			h, _ := mime.Split([]byte(raw))
			names := func(k string) string {
				var s []string
				for _, a := range mime.Addresses(h.Get(k)) {
					s = append(s, a.Name+" "+a.Email)
				}
				return strings.Join(s, "\n")
			}
			if left.Match(names("From"), names("To"), names("Cc"), mime.Words(h.Get("Subject")), func() string {
				if by != nil {
					read()
				}
				return texts[it.UID]
			}) {
				out = append(out, it.UID)
			}
			if trouble != nil {
				return nil, trouble
			}
		}
	}
	return out, nil
}

// Search looks through a folder, or through all of them when folder is "". It gives the newest 200 it finds.
func (e *Engine) Search(id, folder, text string) ([]Head, error) {
	q := imap.ParseQuery(text, time.Now())
	if q.Empty() {
		return nil, errors.New("type something to look for first")
	}
	places := []string{folder}
	if folder == "" {
		places = places[:0]
		if all := e.role(id, "all"); all != "" { // Gmail keeps everything in one place
			places = append(places, all)
		} else {
			fs, err := e.Folders(id, false)
			if err != nil {
				return nil, err
			}
			for _, f := range fs {
				if f.Open && f.Role != "trash" && f.Role != "junk" && len(places) < 80 {
					places = append(places, f.Name)
				}
			}
		}
	}
	const most = 200
	out := []Head{}
	budget, partly := 1500, false // how many messages to look into here, when the server can't do the search
	for _, f := range places {
		var found []Head
		err := e.with(id, f, false, func(c *imap.Client) error {
			found = nil
			us, left, err := c.Find(q)
			if err != nil {
				return err
			}
			sort.Slice(us, func(i, j int) bool { return us[i] < us[j] })
			if left != nil {
				n := old.Min(500, budget)
				if len(us) > n {
					us, partly = us[len(us)-n:], true
				}
				budget -= len(us)
				if us, err = e.sift(c, us, left); err != nil {
					return err
				}
			}
			look := most
			if q.Files != 0 { // only the messages themselves say whether they have files, so look at more of them
				look = 1000
			}
			if len(us) > look {
				us = us[len(us)-look:]
			}
			for len(us) > 0 && len(found) < most { // newest first
				k := old.Min(len(us), 200)
				hs, err := e.heads(c, id, f, us[len(us)-k:])
				if err != nil {
					return err
				}
				us = us[:len(us)-k]
				for _, h := range hs {
					if q.Files == 0 || h.Attached == (q.Files > 0) {
						found = append(found, *h)
					}
				}
			}
			return nil
		})
		var no *imap.Error
		if folder == "" && errors.As(err, &no) {
			continue // one folder that can't be opened doesn't spoil the rest
		}
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
	}
	if partly {
		e.tell("partly", text)
	}
	newest(out)
	return out[:old.Min(len(out), most)], nil
}

// numbered is with, for changing messages by their numbers. When a server has numbered a folder anew since it was last
// listed, the old numbers belong to other messages, so nothing is done.
func (e *Engine) numbered(id, folder string, once bool, f func(*imap.Client) error) error {
	e.cacheMu.Lock()
	v := e.cached(id, folder).Validity
	e.cacheMu.Unlock()
	return e.with(id, folder, once, func(c *imap.Client) error {
		if v != 0 && c.Box.UIDValidity != v {
			return errRenumbered
		}
		return f(c)
	})
}

var errRenumbered = &imap.Error{Status: "NO", Text: "This folder changed on the server. Refresh it and try again."}

func (e *Engine) raw(id, folder string, uid uint32) ([]byte, error) {
	e.cacheMu.Lock()
	v := e.cached(id, folder).Validity
	e.cacheMu.Unlock()
	name := func(v uint32) string { return fmt.Sprintf("mail/%s/%s/%d/%d", id, folder, v, uid) }
	if v != 0 {
		if b, err := e.st.Read(name(v)); err == nil {
			return b, nil
		}
	}
	var b []byte
	err := e.with(id, folder, false, func(c *imap.Client) error {
		if v != 0 && c.Box.UIDValidity != v {
			return errRenumbered
		}
		v = c.Box.UIDValidity
		its, err := c.Fetch(imap.Set([]uint32{uid}), "(UID BODY.PEEK[])", true)
		if err != nil {
			return err
		}
		for _, it := range its {
			if s, ok := it.Body[""]; ok && it.UID == uid {
				b = []byte(s)
			}
		}
		if b == nil {
			return &imap.Error{Status: "NO", Text: "That message isn't there any more."}
		}
		return nil
	})
	if err == nil && len(b) < 25<<20 {
		e.st.Write(name(v), b)
	}
	return b, err
}

// Ready fetches the newest n messages of a folder that aren't on this device yet, so they open at once and without a
// connection. Big ones are left until they're asked for. It takes one at a time, so anything a person does goes first.
func (e *Engine) Ready(ctx context.Context, id, folder string, n int) (int, error) {
	e.cacheMu.Lock()
	c := e.cached(id, folder)
	e.cacheMu.Unlock()
	hs := []Head{}
	for _, h := range c.Heads {
		hs = append(hs, *h)
	}
	newest(hs)
	got := 0
	for _, h := range hs[:old.Min(len(hs), old.Min(n, 500))] {
		if ctx.Err() != nil {
			return got, ctx.Err()
		}
		if h.Size > 3<<20 || e.st.Has(fmt.Sprintf("mail/%s/%s/%d/%d", id, folder, c.Validity, h.UID)) {
			continue
		}
		if _, err := e.raw(id, folder, h.UID); err != nil {
			var no *imap.Error
			if errors.As(err, &no) {
				continue
			}
			return got, err
		}
		got++
		time.Sleep(30 * time.Millisecond)
	}
	return got, nil
}

// Message gives a message, or with inside the message attached to it, or the one attached to that.
func (e *Engine) Message(id, folder string, uid uint32, inside ...int) (*mime.Message, error) {
	b, err := e.Raw(id, folder, uid, inside...)
	if err != nil {
		return nil, err
	}
	return mime.Read(b), nil
}

func (e *Engine) Raw(id, folder string, uid uint32, inside ...int) ([]byte, error) {
	b, err := e.raw(id, folder, uid)
	if err != nil || len(inside) == 0 {
		return b, err
	}
	for _, i := range inside[:old.Min(len(inside), 10)] {
		m := mime.Read(b)
		if i < 0 || i >= len(m.Parts) {
			return nil, errors.New("that attachment isn't there")
		}
		b = m.Parts[i].Data()
	}
	return b, nil
}

func (e *Engine) Part(id, folder string, uid uint32, i int, inside ...int) (*mime.Part, error) {
	m, err := e.Message(id, folder, uid, inside...)
	if err != nil {
		return nil, err
	}
	if i < 0 || i >= len(m.Parts) {
		return nil, errors.New("that attachment isn't there")
	}
	return &m.Parts[i], nil
}

func (e *Engine) edit(id, folder string, f func(*cache)) {
	e.cacheMu.Lock()
	defer e.cacheMu.Unlock()
	c := e.cached(id, folder)
	if c.Validity != 0 {
		f(c)
		e.st.Put("heads/"+id+"/"+folder, c)
	}
}

// Mark sets or clears "seen" or "starred".
func (e *Engine) Mark(id, folder string, uids []uint32, what string, on bool) error {
	fl := map[string]string{"seen": `\Seen`, "starred": `\Flagged`, "answered": `\Answered`}[what]
	if fl == "" || len(uids) == 0 {
		return errors.New("nothing to mark")
	}
	err := e.numbered(id, folder, false, func(c *imap.Client) error { return c.Flag(uids, fl, on) })
	if err == nil {
		e.edit(id, folder, func(c *cache) {
			for _, u := range uids {
				if h := c.Heads[u]; h != nil {
					switch what {
					case "seen":
						h.Seen = on
					case "starred":
						h.Starred = on
					case "answered":
						h.Answered = on
					}
				}
			}
		})
	}
	return err
}

// Move takes messages to a folder, by its name or by what it's for: "archive", "trash", "junk", "inbox".
func (e *Engine) Move(id, folder string, uids []uint32, to, role string) (string, error) {
	if len(uids) == 0 {
		return "", errors.New("nothing to move")
	}
	if role == "archive" && to == "" {
		if to = e.role(id, "archive"); to == "" {
			to = e.role(id, "all") // Gmail: everything lives in All Mail, so archiving is leaving the inbox
		}
	} else if role != "" && to == "" {
		to = e.role(id, role)
	}
	make := ""
	if to == "" {
		make = map[string]string{"archive": "Archive", "trash": "Trash", "junk": "Junk"}[role]
		if make == "" {
			return "", errors.New("there's no folder for that")
		}
		to = make
	}
	if to == folder {
		return to, errors.New("it's already there")
	}
	err := e.numbered(id, folder, true, func(c *imap.Client) error {
		if make != "" {
			if err := c.Create(make); err != nil {
				return err
			}
		}
		return each(uids, func(us []uint32) error { return c.Move(us, to) })
	})
	if err != nil {
		return "", err
	}
	if make != "" {
		e.Folders(id, true)
		e.tell("folders", id)
	}
	e.gone(id, folder, uids)
	return to, nil
}

func (e *Engine) gone(id, folder string, uids []uint32) {
	e.edit(id, folder, func(c *cache) {
		for _, u := range uids {
			if c.Heads[u] != nil && c.Exists > 0 {
				c.Exists--
			}
			delete(c.Heads, u)
		}
	})
}

// Delete moves to the bin; from the bin, junk or drafts it deletes for good.
func (e *Engine) Delete(id, folder string, uids []uint32) (forGood bool, err error) {
	if len(uids) == 0 {
		return false, errors.New("nothing to delete")
	}
	if folder != e.role(id, "trash") && folder != e.role(id, "junk") && folder != e.role(id, "drafts") {
		_, err := e.Move(id, folder, uids, "", "trash")
		return false, err
	}
	err = e.numbered(id, folder, false, func(c *imap.Client) error { return each(uids, c.Delete) })
	if err == nil {
		e.gone(id, folder, uids)
	}
	return true, err
}

func (e *Engine) Create(id, name string) error {
	if name = strings.TrimSpace(name); name == "" || len(name) > 200 || strings.ContainsAny(name, "\r\n*%\"\\") {
		return errors.New("that name won't work for a folder")
	}
	if err := e.with(id, "", true, func(c *imap.Client) error { return c.Create(name) }); err != nil {
		return err
	}
	_, err := e.Folders(id, true)
	e.tell("folders", id)
	return err
}

// Unread counts unread mail in a few folders.
func (e *Engine) Unread(id string, folders []string) (map[string]uint32, error) {
	out := map[string]uint32{}
	err := e.with(id, "", false, func(c *imap.Client) error {
		for _, f := range folders {
			n, err := c.Unread(f)
			var no *imap.Error
			if errors.As(err, &no) {
				continue
			}
			if err != nil {
				return err
			}
			out[f] = n
		}
		return nil
	})
	return out, err
}
