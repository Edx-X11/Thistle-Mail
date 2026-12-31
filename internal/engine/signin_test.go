package engine

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
)

func TestBrowserSignIn(t *testing.T) {
	r := setup(t, true)
	challenge, renewed := "", 0
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		q.ParseForm()
		f := q.PostForm
		out := map[string]any{"error": "invalid_request"}
		sum := sha256.Sum256([]byte(f.Get("code_verifier")))
		switch {
		case f.Get("client_id") != "app" || f.Get("client_secret") != "shh":
		case f.Get("grant_type") == "authorization_code" && f.Get("code") == "yes" && base64.RawURLEncoding.EncodeToString(sum[:]) == challenge && f.Get("redirect_uri") == "http://127.0.0.1:9/signed-in":
			r.s.Renew("one")
			out = map[string]any{"access_token": "one", "refresh_token": "keep", "expires_in": 1} // runs out at once
		case f.Get("grant_type") == "refresh_token" && f.Get("refresh_token") == "keep":
			renewed++
			r.s.Renew("two")
			out = map[string]any{"access_token": "two", "expires_in": 3600}
		}
		json.NewEncoder(w).Encode(out)
	}))
	defer page.Close()
	was := services["google"]
	services["google"] = service{"Google", "https://accounts.example/auth", page.URL, "mail", false}
	t.Cleanup(func() { r.e.Close(); services["google"] = was })
	r.e.web = page.Client()
	var a Account
	app, secret := "app", "shh"
	start := func() (*SignIn, url.Values) {
		s, err := r.e.BrowserStart(a.ID, "google", app, secret, "me@example.com", "http://127.0.0.1:9/signed-in")
		if err != nil {
			t.Fatal(err)
		}
		u, _ := url.Parse(s.Page)
		return s, u.Query()
	}
	a = Account{Provider: "gmail", Name: "Me", Email: "me@example.com", IMAP: imap.Server{Host: "127.0.0.1", Port: r.s.IMAP, Security: "tls"}, SMTP: imap.Server{Host: "127.0.0.1", Port: r.s.SMTP, Security: "tls"}}
	if err := r.e.Remove(r.id); err != nil {
		t.Fatal(err)
	}

	s, q := start()
	challenge = q.Get("code_challenge")
	if strings.Contains(s.Page, "shh") {
		t.Fatal("the secret is in the address")
	}
	if x, err := r.e.BrowserFinish(s.ID, "", a); x != nil || err != nil {
		t.Fatal("finished before anyone said yes", x, err)
	}
	if r.e.BrowserBack(url.Values{"state": {"guess"}, "code": {"evil"}}) || r.e.BrowserBack(url.Values{"code": {"evil"}}) {
		t.Fatal("took an answer to a question it never asked")
	}
	if !r.e.BrowserBack(url.Values{"state": {q.Get("state")}, "code": {"yes"}}) {
		t.Fatal("didn't take the right answer")
	}
	if r.e.BrowserBack(url.Values{"state": {q.Get("state")}, "code": {"again"}}) {
		t.Fatal("took a second answer")
	}
	got, err := r.e.BrowserFinish(s.ID, "", a)
	if err != nil {
		t.Fatal(err)
	}
	if got.Refresh+got.Secret+got.Pass != "" {
		t.Fatal("a secret came back out")
	}
	r.id = got.ID
	if len(r.list("INBOX")) != 3 || renewed == 0 {
		t.Fatal("no mail, or the token was never renewed", renewed)
	}
	if _, err := r.e.BrowserFinish(s.ID, "", a); err == nil {
		t.Fatal("the same sign-in worked twice")
	}

	// signed in again with the address pasted from another computer's browser
	a.ID, app, secret = r.id, "", "" // it knows its own ID by now
	s, q = start()
	challenge = q.Get("code_challenge")
	if _, err := r.e.BrowserFinish(s.ID, "http://127.0.0.1:9/signed-in?code=yes&state="+q.Get("state"), a); err != nil {
		t.Fatal(err)
	}
	// and turned down
	s, q = start()
	r.e.BrowserBack(url.Values{"state": {q.Get("state")}, "error": {"access_denied"}})
	if _, err := r.e.BrowserFinish(s.ID, "", a); err == nil || !strings.Contains(err.Error(), "turned down") {
		t.Fatal(err)
	}
	// back to a password: the tokens go
	a.Sign, a.Pass = "app", strings.ReplaceAll(pass, " ", "")
	r.s.Pass = a.Pass
	if _, err := r.e.Add(a); err != nil {
		t.Fatal(err)
	}
	if x, _ := r.e.account(r.id); x.Refresh+x.Secret+x.Client != "" {
		t.Fatal("old tokens were kept")
	}
}

func TestTypedCode(t *testing.T) {
	r := setup(t, true)
	s, err := r.e.BrowserStart("", "yahoo", "app", "shh", "", "http://127.0.0.1:9/signed-in")
	if err != nil || !s.Type || !strings.Contains(s.Page, "redirect_uri=oob") {
		t.Fatal(s, err)
	}
	r.e.mu.Lock()
	r.e.signins[s.ID].until = time.Now().Add(-time.Minute)
	r.e.mu.Unlock()
	if _, err := r.e.BrowserFinish(s.ID, "code", Account{}); err == nil || !strings.Contains(err.Error(), "ran out of time") {
		t.Fatal(err)
	}
}
