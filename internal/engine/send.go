package engine

import (
	"context"
	"encoding/json"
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
	o.Draft.From = mime.Address{Name: a.Name, Email: a.Email}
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
	if _, err := o.Draft.Write(false); err != nil { // finds mistakes now, and settles its ID so a retry is the same message
		return nil, err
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
		msg, err = o.Draft.Write(false)
	}
	if err == nil {
		var w smtp.Who
		if w, err = e.who(a); err == nil {
			err = smtp.Send(a.SMTP, w, a.Email, o.Draft.Everyone(), msg)
		}
	}
	e.mu.Lock()
	if err != nil {
		o.Tries++
		o.Error = err.Error()
		if a != nil {
			o.Error = friendly(err, a.SMTP.Host, "outgoing").Error()
		}
		if errors.Is(err, smtp.ErrMaybe) {
			o.Error = err.Error()
		}
		if smtp.Permanent(err) || o.Tries >= 8 {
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
					if e.with(a.ID, "", true, func(c *imap.Client) error { _, err := c.Append(sent, `\Seen`, b); return err }) != nil {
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
	d.From = mime.Address{Name: a.Name, Email: a.Email}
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
	if err = e.with(id, "", true, func(c *imap.Client) (err error) { p.UID, err = c.Append(box, `\Draft \Seen`, b); return }); err != nil {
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

// ---- signing in with Microsoft (OAuth 2 device code: a short code typed on their page, on any device)

// MicrosoftClient is Thistle Mail's ID with Microsoft. It's public, not a secret; builds set it with -ldflags.
var MicrosoftClient = ""

const (
	msBase  = "https://login.microsoftonline.com/common/oauth2/v2.0/"
	msScope = "https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send offline_access"
)

type token struct {
	value string
	until time.Time
}

type signin struct {
	client, code string
	until        time.Time
}

type msReply struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Expires int    `json:"expires_in"`
	Error   string `json:"error"`
	About   string `json:"error_description"`
	Code    string `json:"device_code"`
	User    string `json:"user_code"`
	Page    string `json:"verification_uri"`
	Every   int    `json:"interval"`
}

func (e *Engine) microsoft(path string, v url.Values) (*msReply, error) {
	r, err := e.web.PostForm(msBase+path, v)
	if err != nil {
		return nil, errors.New("Microsoft's sign-in page couldn't be reached")
	}
	defer r.Body.Close()
	m := &msReply{}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(m); err != nil {
		return nil, errors.New("Microsoft's sign-in page sent something unexpected")
	}
	return m, nil
}

type SignIn struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Page  string `json:"page"`
	Every int    `json:"every"`
}

func (e *Engine) MicrosoftStart(client string) (*SignIn, error) {
	if client == "" {
		client = MicrosoftClient
	}
	if client == "" {
		return nil, errors.New("this build has no Microsoft client ID, so paste one in first")
	}
	m, err := e.microsoft("devicecode", url.Values{"client_id": {client}, "scope": {msScope}})
	if err != nil {
		return nil, err
	}
	if m.Error != "" {
		return nil, errors.New("Microsoft said: " + strings.SplitN(m.About, "\n", 2)[0])
	}
	if !strings.HasPrefix(m.Page, "https://") {
		return nil, errors.New("Microsoft's sign-in page sent something unexpected")
	}
	s := &SignIn{newID(), m.User, m.Page, old.Max(m.Every, 5)}
	e.mu.Lock()
	e.signins[s.ID] = &signin{client, m.Code, time.Now().Add(time.Duration(m.Expires) * time.Second)}
	e.mu.Unlock()
	return s, nil
}

// MicrosoftFinish asks whether the code has been typed in. Until then it gives nil and no error.
func (e *Engine) MicrosoftFinish(id string, a Account) (*Account, error) {
	e.mu.Lock()
	s := e.signins[id]
	e.mu.Unlock()
	if s == nil || time.Now().After(s.until) {
		return nil, errors.New("that code ran out. Start again for a new one")
	}
	m, err := e.microsoft("token", url.Values{"client_id": {s.client}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {s.code}})
	if err != nil {
		return nil, err
	}
	switch m.Error {
	case "":
	case "authorization_pending", "slow_down":
		return nil, nil
	case "authorization_declined":
		return nil, errors.New("the sign-in was turned down on Microsoft's page")
	default:
		return nil, errors.New("Microsoft said: " + strings.SplitN(m.About, "\n", 2)[0])
	}
	e.mu.Lock()
	delete(e.signins, id)
	e.tokens["new:"+m.Refresh] = token{m.Access, time.Now().Add(time.Duration(m.Expires) * time.Second)}
	e.mu.Unlock()
	defer func() { e.mu.Lock(); delete(e.tokens, "new:"+m.Refresh); e.mu.Unlock() }()
	a.Sign, a.Refresh, a.Client = "microsoft", m.Refresh, s.client
	return e.Add(a)
}

func (e *Engine) token(a *Account) (string, error) {
	e.tokMu.Lock()
	defer e.tokMu.Unlock()
	e.mu.Lock()
	t, signingIn := e.tokens["new:"+a.Refresh] // a sign-in that's just finished, not kept yet
	if !signingIn {
		t = e.tokens[a.ID]
		for _, x := range e.accounts { // it may have been renewed while we waited
			if x.ID == a.ID {
				a.Refresh = x.Refresh
			}
		}
	}
	e.mu.Unlock()
	if time.Until(t.until) > 2*time.Minute {
		return t.value, nil
	}
	m, err := e.microsoft("token", url.Values{"client_id": {a.Client}, "grant_type": {"refresh_token"}, "refresh_token": {a.Refresh}, "scope": {msScope}})
	if err != nil {
		return "", err
	}
	if m.Error == "invalid_grant" || m.Error == "interaction_required" {
		return "", fmt.Errorf("%w: Microsoft wants you to sign in again", imap.ErrAuth)
	}
	if m.Error != "" || m.Access == "" {
		return "", errors.New("Microsoft said: " + strings.SplitN(m.About, "\n", 2)[0])
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tokens[a.ID] = token{m.Access, time.Now().Add(time.Duration(m.Expires) * time.Second)}
	if m.Refresh != "" {
		for _, x := range e.accounts {
			if x.ID == a.ID {
				x.Refresh = m.Refresh
			}
		}
		return m.Access, e.st.Put("accounts", e.accounts)
	}
	return m.Access, nil
}
