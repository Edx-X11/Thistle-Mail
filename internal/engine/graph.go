package engine

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/old"
	"github.com/Edx-X11/Thistle-Mail/internal/smtp"
)

// ---- sending through Microsoft Graph
//
// Microsoft switches off outgoing mail for apps (SMTP) on many new Outlook.com mailboxes and in many companies, and
// leaves the incoming side on. Graph is its other way in. It needs a yes of its own, because one token is only ever
// good for one of Microsoft's services.

const sendScope = "https://graph.microsoft.com/Mail.Send offline_access"

var graphSend = "https://graph.microsoft.com/v1.0/me/sendMail"

const graphMost = 4 << 20 // of base64, Graph's limit for one request

var errSendOff = errors.New("Microsoft has switched off outgoing mail for apps on this mailbox. Turn on sending in Thistle Mail, under the account's name, and it goes by itself")

// final is an answer that trying again won't change.
type final string

func (f final) Error() string { return string(f) }

const errTooBig = final("this message is too big. Microsoft takes about 3 MB at most from this account, attachments included")

func hopeless(err error) bool {
	var f final
	return smtp.Permanent(err) || errors.Is(err, errSendOff) || errors.As(err, &f)
}

func switchedOff(a *Account, err error) bool {
	return err != nil && a.Sign == "microsoft" && strings.Contains(strings.ToLower(err.Error()), "smtpclientauthentication is disabled")
}

// setSend notes how an account sends, and tells the page.
func (e *Engine) setSend(id, how, refresh string) error {
	e.mu.Lock()
	for _, x := range e.accounts {
		if x.ID == id {
			x.Send, x.SendRefresh = how, refresh
		}
	}
	err := e.st.Put("accounts", e.accounts)
	e.mu.Unlock()
	e.tell("sending", id)
	return err
}

// SendingStart asks Microsoft for a code that lets us send for an account that's already here.
func (e *Engine) SendingStart(id string) (*SignIn, error) {
	a, err := e.account(id)
	if err != nil {
		return nil, err
	}
	if a.Sign != "microsoft" {
		return nil, errors.New("only Microsoft accounts need this")
	}
	return e.device(a.Client, sendScope, a.ID)
}

// SendingFinish tells whether the code has been typed in. Mail that was waiting for it then goes.
func (e *Engine) SendingFinish(id string) (bool, error) {
	s, m, err := e.poll(id, true)
	if m == nil || err != nil {
		return false, err
	}
	if m.Access == "" || m.Refresh == "" {
		return false, errors.New("Microsoft's sign-in page sent something unexpected")
	}
	e.mu.Lock()
	delete(e.signins, id)
	e.tokens["send:"+s.send] = token{m.Access, time.Now().Add(time.Duration(m.Expires) * time.Second)}
	e.mu.Unlock()
	if err := e.setSend(s.send, "graph", m.Refresh); err != nil {
		return false, err
	}
	e.mu.Lock()
	for _, o := range e.outbox {
		if o.Account == s.send && o.State == "failed" && o.Error == errSendOff.Error() {
			o.State, o.Error, o.Tries, o.At = "waiting", "", 0, time.Now()
		}
	}
	err = e.st.Put("outbox", e.outbox)
	e.mu.Unlock()
	e.tell("outbox", nil)
	e.nudge()
	return true, err
}

func (e *Engine) sendToken(a *Account) (string, error) {
	e.tokMu.Lock()
	defer e.tokMu.Unlock()
	e.mu.Lock()
	t := e.tokens["send:"+a.ID]
	e.mu.Unlock()
	if time.Until(t.until) > 2*time.Minute {
		return t.value, nil
	}
	m, err := e.microsoft("token", url.Values{"client_id": {a.Client}, "grant_type": {"refresh_token"}, "refresh_token": {a.SendRefresh}, "scope": {sendScope}})
	if err != nil {
		return "", err
	}
	if m.Error == "invalid_grant" || m.Error == "interaction_required" { // taken back, or too old
		e.setSend(a.ID, "off", "")
		return "", errSendOff
	}
	if m.Error != "" || m.Access == "" {
		return "", errors.New("Microsoft said: " + strings.SplitN(m.About, "\n", 2)[0])
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tokens["send:"+a.ID] = token{m.Access, time.Now().Add(time.Duration(m.Expires) * time.Second)}
	if m.Refresh != "" {
		for _, x := range e.accounts {
			if x.ID == a.ID && x.Send == "graph" {
				x.SendRefresh = m.Refresh
			}
		}
		return m.Access, e.st.Put("accounts", e.accounts)
	}
	return m.Access, nil
}

// graph hands a message to Microsoft, which also files it in Sent. Everyone it goes to has to be in its headers, so Bcc
// is in there too, and Microsoft takes that out of the copies.
func (e *Engine) graph(a *Account, msg []byte) error {
	body := []byte(base64.StdEncoding.EncodeToString(msg))
	if len(body) > graphMost {
		return errTooBig
	}
	t, err := e.sendToken(a)
	if err != nil {
		return err
	}
	q, err := http.NewRequest("POST", graphSend, bytes.NewReader(body))
	if err != nil {
		return err
	}
	var begun atomic.Value
	q = q.WithContext(httptrace.WithClientTrace(e.life, &httptrace.ClientTrace{WroteHeaders: func() { begun.Store(true) }}))
	q.Header.Set("Authorization", "Bearer "+t)
	q.Header.Set("Content-Type", "text/plain")
	web := *e.web
	web.Timeout = 2*time.Minute + time.Duration(len(body)/20000)*time.Second
	r, err := web.Do(q)
	if err != nil {
		if begun.Load() != nil {
			return smtp.ErrMaybe
		}
		return errors.New("Microsoft couldn't be reached")
	}
	defer r.Body.Close()
	var no struct {
		Error struct{ Code, Message string }
	}
	json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&no)
	said := strings.TrimSpace(no.Error.Message)
	if said == "" {
		said = r.Status
	}
	switch c := r.StatusCode; {
	case c >= 200 && c < 300:
		return nil
	case c == 401: // perhaps taken back a moment ago: ask for a new token next time
		e.mu.Lock()
		delete(e.tokens, "send:"+a.ID)
		e.mu.Unlock()
		return errors.New("Microsoft said: " + said)
	case c == 429, c == 503:
		return errors.New("Microsoft is busy and asked for a break")
	case c >= 500: // it may have got as far as sending it
		return smtp.ErrMaybe
	case c == 413:
		return final("this message is too big for Microsoft")
	}
	return final("Microsoft said: " + said)
}

// device starts a sign-in with a short code. send is the account it's for, when it's only about sending.
func (e *Engine) device(client, scope, send string) (*SignIn, error) {
	m, err := e.microsoft("devicecode", url.Values{"client_id": {client}, "scope": {scope}})
	if err != nil {
		return nil, err
	}
	if m.Error != "" {
		return nil, errors.New("Microsoft said: " + strings.SplitN(m.About, "\n", 2)[0])
	}
	if !strings.HasPrefix(m.Page, "https://") {
		return nil, errors.New("Microsoft's sign-in page sent something unexpected")
	}
	s := &SignIn{ID: newID(), Code: m.User, Page: m.Page, Every: old.Max(m.Every, 5)}
	e.mu.Lock()
	e.signins[s.ID] = &signin{client: client, code: m.Code, send: send, until: time.Now().Add(time.Duration(m.Expires) * time.Second)}
	e.mu.Unlock()
	return s, nil
}

// poll gives no reply and no error until the code has been typed in.
func (e *Engine) poll(id string, send bool) (*signin, *msReply, error) {
	e.mu.Lock()
	s := e.signins[id]
	e.mu.Unlock()
	if s == nil || s.state != "" || (s.send != "") != send || time.Now().After(s.until) {
		return nil, nil, errors.New("that code ran out. Start again for a new one")
	}
	m, err := e.microsoft("token", url.Values{"client_id": {s.client}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {s.code}})
	if err != nil {
		return nil, nil, err
	}
	switch m.Error {
	case "":
		return s, m, nil
	case "authorization_pending", "slow_down":
		return nil, nil, nil
	case "authorization_declined":
		return nil, nil, errors.New("the sign-in was turned down on Microsoft's page")
	}
	return nil, nil, fmt.Errorf("Microsoft said: %s", strings.SplitN(m.About, "\n", 2)[0])
}
