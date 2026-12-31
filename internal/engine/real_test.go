package engine

import (
	"crypto/rand"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
	"github.com/Edx-X11/Thistle-Mail/internal/store"
)

// Against a real server: REAL_IMAP=127.0.0.1:993 REAL_SMTP=127.0.0.1:465 REAL_USER=me@example.com REAL_PASS=... go test -run Real
func TestRealServer(t *testing.T) {
	if os.Getenv("REAL_IMAP") == "" {
		t.Skip("no real server given")
	}
	at := func(k string) imap.Server {
		h, p, _ := net.SplitHostPort(os.Getenv(k))
		n, _ := strconv.Atoi(p)
		return imap.Server{Host: h, Port: n, Security: "tls"}
	}
	k := make([]byte, 32)
	rand.Read(k)
	st, err := store.Open(t.TempDir(), k)
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	ev, _ := e.Listen()
	e.Start()
	user := os.Getenv("REAL_USER")
	a, err := e.Add(Account{Email: user, Name: "Test", Pass: os.Getenv("REAL_PASS"), Sign: "password", IMAP: at("REAL_IMAP"), SMTP: at("REAL_SMTP")})
	if err != nil {
		t.Fatal(err)
	}
	wait := func(kind string, ok func(any) bool) {
		t.Helper()
		end := time.After(20 * time.Second)
		for {
			select {
			case x := <-ev:
				if x.Type == kind && (ok == nil || ok(x.Data)) {
					return
				}
			case <-end:
				t.Fatalf("no %q in time: %+v", kind, e.States())
			}
		}
	}
	wait("mail", nil)
	for _, n := range []string{"Sent", "Archive", "Öl & Gas"} {
		if err := e.Create(a.ID, n); err != nil && !strings.Contains(strings.ToLower(err.Error()), "exist") {
			t.Fatal(n, err)
		}
	}
	time.Sleep(time.Second)
	d := mime.Draft{To: []mime.Address{{Email: user}}, Subject: "Grüße " + newID(), Text: "Hello\n.\nthere", HTML: "<b>Hello</b>", Files: []mime.File{{Name: "Müll.bin", Data: make([]byte, 300000)}}}
	if _, err := e.Send(Outgoing{Account: a.ID, Draft: d}); err != nil {
		t.Fatal(err)
	}
	wait("mail", func(v any) bool { return len(v.(map[string]any)["new"].([]Head)) > 0 })
	l, err := e.List(a.ID, "INBOX", 60, false)
	if err != nil || l.Heads[0].Subject != d.Subject || !l.Heads[0].Attached || !strings.HasPrefix(l.Heads[0].Preview, "Hello") {
		t.Fatalf("%+v %v", l, err)
	}
	u := l.Heads[0].UID
	m, err := e.Message(a.ID, "INBOX", u)
	if err != nil || len(m.Parts) != 1 || m.Parts[0].Size != 300000 || m.Parts[0].Name != "Müll.bin" {
		t.Fatalf("%+v %v", m, err)
	}
	if err := e.Mark(a.ID, "INBOX", []uint32{u}, "starred", true); err != nil {
		t.Fatal(err)
	}
	if h, err := e.Search(a.ID, "INBOX", "there"); err != nil || len(h) == 0 {
		t.Fatal(h, err)
	}
	for _, q := range []string{"there has:file is:starred", "newer:2d bigger:100kb", "there -zebra", "there -\"süße Übung\" smaller:9mb"} {
		if h, err := e.Search(a.ID, "", q); err != nil || len(h) == 0 {
			t.Fatal(q, h, err)
		}
	}
	fs, err := e.Folders(a.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fs {
		if f.Title == "Öl & Gas" {
			if _, err := e.Move(a.ID, "INBOX", []uint32{u}, f.Name, ""); err != nil {
				t.Fatal(err)
			}
			if x, err := e.List(a.ID, f.Name, 60, false); err != nil || len(x.Heads) != 1 || !x.Heads[0].Starred {
				t.Fatalf("%+v %v", x, err)
			}
		}
	}
	if l, _ = e.List(a.ID, "INBOX", 60, false); len(l.Heads) > 0 && l.Heads[0].UID == u {
		t.Fatal("still in the inbox")
	}
}
