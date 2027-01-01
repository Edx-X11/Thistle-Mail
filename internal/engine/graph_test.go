package engine

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
)

// Microsoft lets new mailboxes be read by apps, but not send through its outgoing server.
func TestSendingThroughGraph(t *testing.T) {
	r := setup(t, true)
	var mu sync.Mutex
	said, answer, no, revoked := []string{}, 202, `{}`, false
	page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if q.URL.Path == "/send" {
			b, _ := io.ReadAll(q.Body)
			m, err := base64.StdEncoding.DecodeString(string(b))
			if q.Header.Get("Authorization") != "Bearer s-access" || q.Header.Get("Content-Type") != "text/plain" || err != nil {
				w.WriteHeader(401)
				return
			}
			w.WriteHeader(answer)
			if answer == 202 {
				said = append(said, string(m))
			}
			fmt.Fprint(w, no)
			return
		}
		q.ParseForm()
		f, out := q.PostForm, map[string]any{"error": "invalid_request"}
		kind := "m"
		if strings.Contains(f.Get("scope"), "graph") || strings.HasPrefix(f.Get("device_code")+f.Get("refresh_token"), "s-") {
			kind = "s"
		}
		if kind == "m" && strings.Contains(f.Get("scope"), "graph") || kind == "s" && strings.Contains(f.Get("scope"), "outlook.office") {
			t.Error("one token for two services")
		}
		switch {
		case f.Get("client_id") != "app":
		case q.URL.Path == "/devicecode":
			out = map[string]any{"device_code": kind + "-code", "user_code": "ABC", "verification_uri": "https://example.com/", "expires_in": 900}
		case revoked:
			out = map[string]any{"error": "invalid_grant"}
		default:
			out = map[string]any{"access_token": kind + "-access", "refresh_token": kind + "-keep", "expires_in": 1}
		}
		json.NewEncoder(w).Encode(out)
	}))
	defer page.Close()
	base, send, was := msBase, graphSend, services["microsoft"]
	msBase, graphSend = page.URL+"/", page.URL+"/send"
	services["microsoft"] = service{"Microsoft", "", page.URL + "/token", msScope, false}
	t.Cleanup(func() { r.e.Close(); msBase, graphSend, services["microsoft"] = base, send, was })
	r.e.web = page.Client()
	r.s.Renew("m-access")
	r.s.Mute(true)
	if err := r.e.Remove(r.id); err != nil {
		t.Fatal(err)
	}
	a := Account{Provider: "outlook", Name: "Me", Email: "me@example.com", Files: true, Send: "graph", IMAP: imap.Server{Host: "127.0.0.1", Port: r.s.IMAP, Security: "tls"}, SMTP: imap.Server{Host: "127.0.0.1", Port: r.s.SMTP, Security: "tls"}}
	s, err := r.e.MicrosoftStart("app")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.SendingFinish(s.ID); err == nil {
		t.Fatal("one kind of sign-in finished as the other")
	}
	got, err := r.e.MicrosoftFinish(s.ID, a)
	if err != nil || got.Send != "off" {
		t.Fatal("a mailbox that can be read wasn't added: ", got, err)
	}
	r.id = got.ID
	if len(r.list("INBOX")) != 3 {
		t.Fatal("no mail")
	}
	draft := mime.Draft{To: []mime.Address{{Email: "you@example.com"}}, Bcc: []mime.Address{{Email: "hidden@example.com"}}, Subject: "Through the other door", Text: "Hi"}
	post := func() {
		if _, err := r.e.Send(Outgoing{Account: r.id, Draft: draft}); err != nil {
			t.Fatal(err)
		}
	}
	post()
	r.wait("failed", func(d any) bool { return strings.Contains(d.(map[string]string)["error"], "Turn on sending") })

	if s, err = r.e.SendingStart(r.id); err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.MicrosoftFinish(s.ID, a); err == nil {
		t.Fatal("one kind of sign-in finished as the other")
	}
	if ok, err := r.e.SendingFinish(s.ID); !ok || err != nil {
		t.Fatal(ok, err)
	}
	r.wait("sent", nil) // what was waiting goes by itself
	mu.Lock()
	if len(said) != 1 || !strings.Contains(said[0], "Bcc: hidden@example.com") && !strings.Contains(said[0], "Bcc: <hidden@example.com>") {
		t.Fatal(said)
	}
	mu.Unlock()
	for _, p := range r.e.Accounts() {
		if p.SendRefresh != "" || p.Send != "graph" {
			t.Fatal("a secret came out, or it was forgotten", p)
		}
	}
	// signing in again leaves it on
	s, _ = r.e.MicrosoftStart("app")
	a.ID = r.id
	if got, err = r.e.MicrosoftFinish(s.ID, a); err != nil || got.Send != "graph" {
		t.Fatal(got, err)
	}

	set := func(code int, text string) { mu.Lock(); answer, no = code, text; mu.Unlock() }
	fails := func(want string) {
		t.Helper()
		post()
		r.wait("failed", func(d any) bool {
			if x := d.(map[string]string)["error"]; !strings.Contains(x, want) {
				t.Fatal(x)
			}
			return true
		})
	}
	set(403, `{"error":{"code":"ErrorSendAsDenied","message":"The user account does not have permission to send as this sender."}}`)
	fails("permission to send as")
	set(500, `oops`)
	fails("may have been sent")
	set(202, ``)
	draft.Text = strings.Repeat("A long line of words. ", 200000)
	if _, err := r.e.Send(Outgoing{Account: r.id, Draft: draft}); err == nil || !strings.Contains(err.Error(), "too big") {
		t.Fatal(err)
	}
	draft.Text = "Hi"
	mu.Lock()
	revoked = true
	mu.Unlock()
	fails("Turn on sending")
	for _, p := range r.e.Accounts() {
		if p.Send != "off" {
			t.Fatal("still thinks it can send")
		}
	}
	if len(r.s.Outgoing()) != 0 {
		t.Fatal("something went the old way")
	}
}
