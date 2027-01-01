package engine

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
	"github.com/Edx-X11/Thistle-Mail/internal/old"
	"github.com/Edx-X11/Thistle-Mail/internal/smtp"
)

// Outgoing is a message waiting to go. It waits a few seconds, so sending can be undone, or until a chosen time.
type Outgoing struct {
	ID      string     `json:"id"`
	Account string     `json:"account"`
	Draft   mime.Draft `json:"draft"`
	At      time.Time  `json:"at"`
	State   string     `json:"state"` // waiting, sending or failed
	Error   string     `json:"error,omitempty"`
	Tries   int        `json:"tries"`
	// Reply is the message this answers, to mark it answered. Old is the saved draft it replaces.
	Reply *Place `json:"reply,omitempty"`
	Old   *Place `json:"old,omitempty"`
}

type Place struct {
	Folder string `json:"folder"`
	UID    uint32 `json:"uid"`
}

func (e *Engine) nudge() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

const biggest = 25 << 20

func (e *Engine) Send(o Outgoing) (*Outgoing, error) {
	a, err := e.account(o.Account)
	if err != nil {
		return nil, err
	}
	if a.Sign == "web" {
		return nil, errors.New("this account sends from its own site")
	}
	o.Draft.From = a.sender(o.Draft.From)
	if len(o.Draft.Everyone()) == 0 {
		return nil, errors.New("say who it's for first")
	}
	size := 0
	for _, f := range o.Draft.Files {
		size += len(f.Data)
	}
	if size > biggest {
		return nil, fmt.Errorf("the attachments come to %d MB. Most mail servers stop at 25", size>>20)
	}
	b, err := o.Draft.Write(a.Send == "graph") // finds mistakes now, and settles its ID so a retry is the same message
	if err != nil {
		return nil, err
	}
	if a.Send == "graph" && base64.StdEncoding.EncodedLen(len(b)) > graphMost {
		return nil, errTooBig
	}
	o.ID, o.State, o.Error, o.Tries = newID(), "waiting", "", 0
	if o.At.IsZero() {
		o.At = time.Now()
	}
	e.mu.Lock()
	e.outbox = append(e.outbox, &o)
	err = e.st.Put("outbox", e.outbox)
	c := o
	e.mu.Unlock()
	e.tell("outbox", nil)
	e.nudge()
	return &c, err
}

func (e *Engine) Outbox() []Outgoing {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := []Outgoing{}
	for _, o := range e.outbox {
		c := *o
		c.Draft.Files = nil
		out = append(out, c)
	}
	return out
}

// Cancel takes a message back, whole, if it hasn't started going.
func (e *Engine) Cancel(id string) (*Outgoing, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, o := range e.outbox {
		if o.ID == id {
			if o.State == "sending" {
				return nil, errors.New("too late, it's on its way")
			}
			e.outbox = append(e.outbox[:i:i], e.outbox[i+1:]...)
			return o, e.st.Put("outbox", e.outbox)
		}
	}
	return nil, errors.New("too late, it has gone")
}

func (e *Engine) Retry(id string) error {
	e.mu.Lock()
	for _, o := range e.outbox {
		if o.ID == id && o.State == "failed" {
			o.State, o.Error, o.Tries, o.At = "waiting", "", 0, time.Now()
		}
	}
	err := e.st.Put("outbox", e.outbox)
	e.mu.Unlock()
	e.tell("outbox", nil)
	e.nudge()
	return err
}

func (e *Engine) sender() {
	for {
		e.mu.Lock()
		var next *Outgoing
		for _, o := range e.outbox {
			if o.State == "waiting" && (next == nil || o.At.Before(next.At)) {
				next = o
			}
		}
		wait := time.Hour
		if next != nil {
			wait = time.Until(next.At)
			if wait <= 0 {
				next.State = "sending"
				e.st.Put("outbox", e.outbox)
			}
		}
		e.mu.Unlock()
		if next != nil && wait <= 0 {
			e.deliver(next)
			continue
		}
		select {
		case <-e.life.Done():
			return
		case <-e.wake:
		case <-time.After(old.Min(wait, time.Minute)): // a laptop's clock jumps when it wakes, so look every minute
		}
	}
}

func (e *Engine) deliver(o *Outgoing) {
	e.tell("outbox", nil)
	a, err := e.account(o.Account)
	var msg []byte
	if err == nil {
		msg, err = o.Draft.Write(a.Send == "graph")
	}
	switch {
	case err != nil:
	case a.Send == "graph":
		err = e.graph(a, msg)
	case a.Send == "off":
		err = errSendOff
	default:
		var w smtp.Who
		if w, err = e.who(a); err == nil {
			e.outgoing(a, w)
			err = smtp.Send(a.SMTP, w, o.Draft.From.Email, o.Draft.Everyone(), msg)
		}
		if switchedOff(a, err) {
			e.setSend(a.ID, "off", "")
			err = errSendOff
		}
	}
	e.mu.Lock()
	if err != nil {
		o.Tries++
		o.Error = err.Error()
		if a != nil && a.Send == "" && !errors.Is(err, errSendOff) {
			o.Error = friendly(err, a.SMTP.Host, "outgoing").Error()
		}
		if errors.Is(err, smtp.ErrMaybe) {
			o.Error = err.Error()
		}
		if hopeless(err) || o.Tries >= 8 {
			o.State = "failed"
		} else {
			o.State, o.At = "waiting", time.Now().Add(old.Min(time.Hour, 20*time.Second<<o.Tries))
		}
	} else {
		for i, x := range e.outbox {
			if x == o {
				e.outbox = append(e.outbox[:i:i], e.outbox[i+1:]...)
				break
			}
		}
	}
	e.st.Put("outbox", e.outbox)
	failed, why := o.State == "failed", o.Error
	e.mu.Unlock()
	e.tell("outbox", nil)
	if err != nil {
		if failed {
			e.tell("failed", map[string]string{"subject": o.Draft.Subject, "error": why})
		}
		return
	}
	e.tell("sent", map[string]string{"account": a.ID, "subject": o.Draft.Subject})
	go func() { // it has gone: what follows is tidying, and mustn't look like a failure
		if !a.Files {
			if sent := e.role(a.ID, "sent"); sent != "" {
				if b, err := o.Draft.Write(true); err == nil {
					if e.with(a.ID, "", true, func(c *imap.Client) error { _, err := c.Append(sent, `\Seen`, time.Time{}, b); return err }) != nil {
						e.tell("note", "Your message was sent, but a copy couldn't be put in Sent.")
					}
				}
			}
		}
		if o.Reply != nil {
			e.Mark(a.ID, o.Reply.Folder, []uint32{o.Reply.UID}, "answered", true)
		}
		if o.Old != nil {
			e.Delete(a.ID, o.Old.Folder, []uint32{o.Old.UID})
		}
	}()
}

// SaveDraft puts a draft in the Drafts folder, in place of an older copy.
func (e *Engine) SaveDraft(id string, d mime.Draft, old *Place) (*Place, error) {
	a, err := e.account(id)
	if err != nil {
		return nil, err
	}
	d.From = a.sender(d.From)
	for _, l := range []*[]mime.Address{&d.To, &d.Cc, &d.Bcc} { // half-typed addresses stay out
		var ok []mime.Address
		for _, x := range *l {
			if mime.Check(x.Email) == nil {
				ok = append(ok, x)
			}
		}
		*l = ok
	}
	d.ID = ""
	b, err := d.Write(true)
	if err != nil {
		return nil, err
	}
	box := e.role(id, "drafts")
	if box == "" {
		return nil, errors.New("this account has no Drafts folder")
	}
	p := &Place{Folder: box}
	if err = e.with(id, "", true, func(c *imap.Client) (err error) { p.UID, err = c.Append(box, `\Draft \Seen`, time.Time{}, b); return }); err != nil {
		return nil, err
	}
	if old != nil && old.UID != 0 && old.Folder == box {
		e.Delete(id, box, []uint32{old.UID})
	}
	return p, nil
}

// ---- the web, for feeds and one-click unsubscribing

func (e *Engine) Fetch(ctx context.Context, u string) (body []byte, kind, final string, err error) {
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" && p.Scheme != "http" || p.Host == "" {
		return nil, "", "", errors.New("that isn't a web address")
	}
	q, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, "", "", err
	}
	q.Header.Set("User-Agent", "ThistleMail (+https://github.com/Edx-X11/Thistle-Mail)")
	q.Header.Set("Accept", "application/atom+xml, application/rss+xml, application/feed+json, application/xml, text/html;q=0.5, */*;q=0.1")
	r, err := e.web.Do(q)
	if err != nil {
		if errors.Is(err, errPrivate) {
			err = errPrivate
		}
		return nil, "", "", err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, "", "", fmt.Errorf("%s answered %s", p.Host, r.Status)
	}
	body, err = io.ReadAll(io.LimitReader(r.Body, 6<<20))
	return body, r.Header.Get("Content-Type"), r.Request.URL.String(), err
}

// Unsubscribe presses a newsletter's one-click button (RFC 8058). The message itself has to offer it.
func (e *Engine) Unsubscribe(id, folder string, uid uint32) error {
	m, err := e.Message(id, folder, uid)
	if err != nil {
		return err
	}
	if m.OneClick {
		for _, u := range m.Unsubscribe {
			if !strings.HasPrefix(u, "https://") {
				continue
			}
			c := *e.web
			c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			r, err := c.Post(u, "application/x-www-form-urlencoded", strings.NewReader("List-Unsubscribe=One-Click"))
			if err != nil {
				return errors.New("the newsletter's server couldn't be reached")
			}
			r.Body.Close()
			if r.StatusCode >= 400 {
				return fmt.Errorf("the newsletter's server answered %s", r.Status)
			}
			return nil
		}
	}
	return errors.New("this newsletter has no one-click way out")
}
