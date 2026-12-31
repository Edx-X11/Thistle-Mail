package engine

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/old"
)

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
	// for signing in through a browser
	kind, secret, state, verifier, back, no string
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
	return e.form("Microsoft", msBase+path, v)
}

func (e *Engine) form(who, to string, v url.Values) (*msReply, error) {
	r, err := e.web.PostForm(to, v)
	if err != nil {
		return nil, errors.New(who + "'s sign-in page couldn't be reached")
	}
	defer r.Body.Close()
	m := &msReply{}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(m); err != nil {
		return nil, errors.New(who + "'s sign-in page sent something unexpected")
	}
	return m, nil
}

type SignIn struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Page  string `json:"page"`
	Every int    `json:"every"`
	Type  bool   `json:"type"` // the provider shows a code to type here, and doesn't send the browser back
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
	s := &SignIn{ID: newID(), Code: m.User, Page: m.Page, Every: old.Max(m.Every, 5)}
	e.mu.Lock()
	e.signins[s.ID] = &signin{client: client, code: m.Code, until: time.Now().Add(time.Duration(m.Expires) * time.Second)}
	e.mu.Unlock()
	return s, nil
}

// MicrosoftFinish asks whether the code has been typed in. Until then it gives nil and no error.
func (e *Engine) MicrosoftFinish(id string, a Account) (*Account, error) {
	e.mu.Lock()
	s := e.signins[id]
	e.mu.Unlock()
	if s == nil || s.state != "" || time.Now().After(s.until) {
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
	a.Sign, a.Client = "microsoft", s.client
	return e.signed(id, a, m)
}

// signed keeps an account whose owner has just said yes on their provider's page.
func (e *Engine) signed(id string, a Account, m *msReply) (*Account, error) {
	e.mu.Lock()
	delete(e.signins, id)
	e.tokens["new:"+m.Refresh] = token{m.Access, time.Now().Add(time.Duration(m.Expires) * time.Second)}
	e.mu.Unlock()
	defer func() { e.mu.Lock(); delete(e.tokens, "new:"+m.Refresh); e.mu.Unlock() }()
	a.Refresh, a.Pass = m.Refresh, ""
	return e.Add(a)
}

// ---- signing in through the browser (OAuth 2 with PKCE; the provider's page sends the person back to this device)

// These say which app is asking. A desktop app can't keep a secret, so providers don't treat its "secret" as one.
// Builds set them with -ldflags.
var GoogleClient, GoogleSecret, YahooClient, YahooSecret = "", "", "", ""

type service struct {
	name, auth, token, scope string
	typed                    bool // it only sends people back to https addresses, so it shows them a code instead
}

var services = map[string]service{
	"microsoft": {"Microsoft", "", msBase + "token", msScope, false},
	"google":    {"Google", "https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token", "https://mail.google.com/", false},
	"yahoo":     {"Yahoo", "https://api.login.yahoo.com/oauth2/request_auth", "https://api.login.yahoo.com/oauth2/get_token", "openid mail-w", true},
}

// Built says which sign-ins this build has an ID of its own for.
func Built() map[string]bool {
	return map[string]bool{"microsoft": MicrosoftClient != "", "google": GoogleClient != "", "yahoo": YahooClient != ""}
}

func secretText() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// BrowserStart gives the provider's page to open. id is the account that's signing in again, if it is one. back is our own address, where it sends the person afterwards.
func (e *Engine) BrowserStart(id, kind, client, secret, email, back string) (*SignIn, error) {
	v, ok := services[kind]
	if !ok || v.auth == "" {
		return nil, errors.New("there's no browser sign-in for that provider")
	}
	if a, err := e.account(id); client == "" && err == nil && a.Sign == kind {
		client, secret = a.Client, a.Secret
	}
	if client == "" {
		client, secret = GoogleClient, GoogleSecret
		if kind == "yahoo" {
			client, secret = YahooClient, YahooSecret
		}
	}
	if client == "" {
		return nil, errors.New("this build has no " + v.name + " client ID, so paste one in first")
	}
	if v.typed {
		back = "oob"
	}
	s := &signin{client: client, secret: secret, kind: kind, state: secretText(), verifier: secretText(), back: back, until: time.Now().Add(15 * time.Minute)}
	sum := sha256.Sum256([]byte(s.verifier))
	q := url.Values{"client_id": {client}, "redirect_uri": {back}, "response_type": {"code"}, "scope": {v.scope}, "state": {s.state}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "login_hint": {email}}
	if kind == "google" { // without these there's no lasting token
		q.Set("access_type", "offline")
		q.Set("prompt", "consent")
	}
	out := &SignIn{ID: newID(), Page: v.auth + "?" + q.Encode(), Every: 1, Type: v.typed}
	e.mu.Lock()
	e.signins[out.ID] = s
	e.mu.Unlock()
	return out, nil
}

// BrowserBack takes what the provider's page sent back. Only an answer to a question we asked counts, and only once.
func (e *Engine) BrowserBack(q url.Values) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, s := range e.signins {
		if s.state != "" && s.state == q.Get("state") && time.Now().Before(s.until) && s.code == "" && s.no == "" {
			if s.code = q.Get("code"); s.code == "" {
				if s.no = "the sign-in was turned down on " + services[s.kind].name + "'s page"; q.Get("error") != "access_denied" && q.Get("error") != "" {
					s.no = services[s.kind].name + " said: " + q.Get("error")
				}
			}
			return s.code != ""
		}
	}
	return false
}

// BrowserFinish gives nil and no error until the person is back. typed is a code they were shown, or the address
// their browser ended on when it couldn't reach us, as from a terminal on another computer.
func (e *Engine) BrowserFinish(id, typed string, a Account) (*Account, error) {
	typed = strings.TrimSpace(typed)
	if u, err := url.Parse(typed); err == nil && u.Query().Get("state") != "" {
		if !e.BrowserBack(u.Query()) {
			return nil, errors.New("that address isn't from this sign-in")
		}
		typed = ""
	}
	e.mu.Lock()
	s := e.signins[id]
	var x signin
	if s != nil && s.state != "" {
		if typed != "" && s.back == "oob" {
			s.code = typed
		}
		x = *s
	}
	if x.no != "" || x.code != "" {
		delete(e.signins, id)
	}
	e.mu.Unlock()
	if s == nil || time.Now().After(x.until) { // x is empty for another kind of sign-in
		return nil, errors.New("that sign-in ran out of time. Start again")
	}
	if x.no != "" {
		return nil, errors.New(x.no)
	}
	if x.code == "" {
		return nil, nil
	}
	v := services[x.kind]
	q := url.Values{"client_id": {x.client}, "grant_type": {"authorization_code"}, "code": {x.code}, "code_verifier": {x.verifier}, "redirect_uri": {x.back}}
	if x.secret != "" {
		q.Set("client_secret", x.secret)
	}
	m, err := e.form(v.name, v.token, q)
	if err != nil {
		return nil, err
	}
	if m.Error != "" || m.Access == "" || m.Refresh == "" {
		return nil, fmt.Errorf("%s said: %s", v.name, strings.TrimSpace(m.Error+" "+m.About))
	}
	a.Sign, a.Client, a.Secret = x.kind, x.client, x.secret
	return e.signed(id, a, m)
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
	v := services[a.Sign]
	q := url.Values{"client_id": {a.Client}, "grant_type": {"refresh_token"}, "refresh_token": {a.Refresh}}
	if a.Secret != "" {
		q.Set("client_secret", a.Secret)
	}
	if a.Sign == "microsoft" {
		q.Set("scope", v.scope)
	}
	m, err := e.form(v.name, v.token, q)
	if err != nil {
		return "", err
	}
	if m.Error == "invalid_grant" || m.Error == "interaction_required" {
		return "", fmt.Errorf("%w: %s wants you to sign in again", imap.ErrAuth, v.name)
	}
	if m.Error != "" || m.Access == "" {
		return "", errors.New(v.name + " said: " + strings.SplitN(m.About, "\n", 2)[0])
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
