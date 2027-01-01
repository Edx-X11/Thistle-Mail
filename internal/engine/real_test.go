package engine

import (
	"bytes"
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
	// who fills the inbox, and finding an answer by its headers
	who, _, err := e.Senders(a.ID, "INBOX")
	if err != nil || len(who) == 0 || !strings.EqualFold(who[0].Email, user) || who[0].Kept == 0 || who[0].Size < 300000 {
		t.Fatalf("%+v %v", who, err)
	}
	asked := "<" + newID() + "@example.com>"
	if _, err := e.Send(Outgoing{Account: a.ID, Draft: mime.Draft{To: d.To, Subject: "Answer", Text: "x", InReplyTo: asked, References: []string{asked}}}); err != nil {
		t.Fatal(err)
	}
	wait("mail", func(v any) bool { return len(v.(map[string]any)["new"].([]Head)) > 0 })
	if err := e.with(a.ID, "INBOX", false, func(c *imap.Client) error {
		if us, err := c.Answers(asked); err != nil || len(us) != 1 {
			t.Errorf("answers: %v %v", us, err)
		}
		if us, err := c.Answers("<nobody@example.com>"); err != nil || len(us) != 0 {
			t.Errorf("answers to nothing: %v %v", us, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if h, err := e.Replied(a.ID, asked, []string{"who@example.com"}, "Question", time.Now().Add(-time.Hour)); err != nil || h != nil {
		t.Fatal("my own mail isn't an answer", h, err)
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

	// whole folders: out, in, renamed, removed
	fs, _ = e.Folders(a.ID, true)
	for _, f := range fs {
		if f.Title != "Öl & Gas" {
			continue
		}
		var x, y bytes.Buffer
		if n, err := e.Export(e.life, a.ID, f.Name, &x, func() {}); err != nil || n != 1 {
			t.Fatal(n, err)
		}
		name := "Kopie ä " + newID()
		if err := e.Create(a.ID, name); err != nil {
			t.Fatal(err)
		}
		to := ""
		for _, g := range must(e.Folders(a.ID, false)) {
			if g.Title == name {
				to = g.Name
			}
		}
		for want := (Brought{1, 0, 0}); ; want = (Brought{0, 1, 0}) { // the second time it's all there already
			b, err := e.Import(e.life, a.ID, to, bytes.NewReader(x.Bytes()), func(Brought) {})
			if err != nil || b != want {
				t.Fatal(b, want, err)
			}
			if b.Here == 1 {
				break
			}
		}
		same := func(b bytes.Buffer) string {
			_, rest, _ := strings.Cut(b.String(), "\n")
			if os.Getenv("REAL_MIXES_NOON") != "" { // leaves out the first line, which has the time it arrived
				return rest
			}
			return b.String()
		}
		if _, err := e.Export(e.life, a.ID, to, &y, func() {}); err != nil || same(y) != same(x) {
			t.Fatalf("not the same after going out and in: %v\n%.600s\n---\n%.600s", err, x.String(), y.String())
		}
		if _, err := e.ReadAll(a.ID, to); err != nil {
			t.Fatal(err)
		}
		if to, err = e.Rename(a.ID, to, "Ümbenannt "+newID()); err != nil {
			t.Fatal(err)
		}
		if x, err := e.List(a.ID, to, 60, false); err != nil || len(x.Heads) != 1 || !x.Heads[0].Starred || !x.Heads[0].Seen {
			t.Fatalf("%+v %v", x, err)
		}
		if e.role(a.ID, "trash") == "" { // it's made when something is first thrown away
			u := must(e.List(a.ID, to, 60, false)).Heads[0].UID
			if _, err := e.Delete(a.ID, to, []uint32{u}); err != nil {
				t.Fatal(err)
			}
		}
		if e.role(a.ID, "trash") == "" {
			t.Log("this server doesn't say which folder is the bin")
			if err := e.with(a.ID, "", true, func(c *imap.Client) error { c.Select("INBOX"); return c.RemoveFolder(to) }); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if _, err := e.RemoveFolder(a.ID, to); err != nil {
			if os.Getenv("REAL_CANT_REMOVE") != "" && cut(err) {
				t.Log("not removed, as expected here:", err)
				continue
			}
			t.Fatal(err)
		}
		if _, err := e.Empty(a.ID, e.role(a.ID, "trash")); err != nil {
			t.Fatal(err)
		}
		if x, err := e.List(a.ID, e.role(a.ID, "trash"), 60, false); err != nil || len(x.Heads) != 0 {
			t.Fatalf("%+v %v", x, err)
		}
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
