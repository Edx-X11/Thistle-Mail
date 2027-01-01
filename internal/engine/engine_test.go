package engine

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/fake"
	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
	"github.com/Edx-X11/Thistle-Mail/internal/store"
)

const pass = `p"a\s ß`

func letter(from, subject, body string, extra ...string) []byte {
	return []byte("From: " + from + "\nTo: me@example.com\nSubject: " + subject + "\nMessage-ID: <" + strings.ReplaceAll(subject, " ", ".") + "@x>\nDate: " + time.Now().Format(time.RFC1123Z) + "\n" + strings.Join(extra, "") + "\n" + body + "\n")
}

type rig struct {
	t   *testing.T
	s   *fake.Server
	e   *Engine
	id  string
	dir string
	key []byte
	ev  chan Event
}

func (r *rig) open() {
	st, err := store.Open(r.dir, r.key)
	if err != nil {
		r.t.Fatal(err)
	}
	if r.e, err = New(st); err != nil {
		r.t.Fatal(err)
	}
	r.ev, _ = r.e.Listen()
	r.e.Start()
	r.t.Cleanup(r.e.Close)
}

func (r *rig) wait(kind string, ok func(any) bool) {
	r.t.Helper()
	end := time.After(8 * time.Second)
	for {
		select {
		case e := <-r.ev:
			if e.Type == kind && (ok == nil || ok(e.Data)) {
				return
			}
		case <-end:
			r.t.Fatalf("no %q in time", kind)
		}
	}
}

func setup(t *testing.T, plus bool) *rig {
	s, err := fake.New("me@example.com", pass, plus)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	dir, err := os.MkdirTemp("", "thistle-mail")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // the engine may still be finishing a file
		for i := 0; i < 50 && os.RemoveAll(dir) != nil; i++ {
			time.Sleep(20 * time.Millisecond)
		}
	})
	r := &rig{t: t, s: s, dir: dir, key: make([]byte, 32)}
	rand.Read(r.key)
	for i, n := range []string{"First", "Second", "Third"} {
		s.Put("INBOX", letter("Morag <morag@example.com>", n, "Hello from "+n), time.Now().Add(time.Duration(i-5)*time.Minute))
	}
	r.open()
	a, err := r.e.Add(Account{Provider: "other", Name: "Me", Email: "me@example.com", Pass: pass, Sign: "password", IMAP: imap.Server{Host: "127.0.0.1", Port: s.IMAP, Security: "tls"}, SMTP: imap.Server{Host: "127.0.0.1", Port: s.SMTP, Security: "tls"}})
	if err != nil {
		t.Fatal(err)
	}
	if a.Pass != "" {
		t.Fatal("the password came back out")
	}
	r.id = a.ID
	r.wait("mail", nil)
	return r
}

func (r *rig) list(folder string) []Head {
	r.t.Helper()
	l, err := r.e.List(r.id, folder, 60, false)
	if err != nil {
		r.t.Fatal(err)
	}
	return l.Heads
}

func both(t *testing.T, f func(*testing.T, *rig)) {
	t.Run("modern", func(t *testing.T) { f(t, setup(t, true)) })
	t.Run("plain", func(t *testing.T) { f(t, setup(t, false)) })
}

func TestMailbox(t *testing.T) {
	both(t, func(t *testing.T, r *rig) {
		l := r.list("INBOX")
		if len(l) != 3 || l[0].Subject != "Third" || l[0].Preview != "Hello from Third" || l[0].Seen {
			t.Fatalf("%+v", l)
		}
		if err := r.e.Mark(r.id, "INBOX", []uint32{l[0].UID}, "seen", true); err != nil {
			t.Fatal(err)
		}
		if !r.list("INBOX")[0].Seen {
			t.Fatal("not marked")
		}
		if to, err := r.e.Move(r.id, "INBOX", []uint32{l[1].UID}, "", "archive"); err != nil || to != "Archive" {
			t.Fatal(to, err)
		}
		if good, err := r.e.Delete(r.id, "INBOX", []uint32{l[2].UID}); err != nil || good {
			t.Fatal(good, err)
		}
		if a, b := r.list("Archive"), r.list("Trash"); len(a) != 1 || a[0].Subject != "Second" || len(b) != 1 {
			t.Fatal(a, b)
		} else if good, err := r.e.Delete(r.id, "Trash", []uint32{b[0].UID}); err != nil || !good {
			t.Fatal(good, err)
		}
		if err := r.e.Create(r.id, "Öl & Gas"); err != nil {
			t.Fatal(err)
		}
		fs, err := r.e.Folders(r.id, true)
		if err != nil || fs[len(fs)-1].Title != "Öl & Gas" || fs[len(fs)-2].Title != "Föhr" {
			t.Fatal(fs, err)
		}
		if h, err := r.e.Search(r.id, "INBOX", "hello from THIRD"); err != nil || len(h) != 1 {
			t.Fatal(h, err)
		}
		if h, err := r.e.Search(r.id, "INBOX", "Übung"); err != nil || len(h) != 0 {
			t.Fatal(h, err)
		}
		r.s.Put("Archive", letter("Jürgen <j@example.de>", "Grüße", "Bis bald", "Content-Type: multipart/mixed; boundary=b\n\n--b\n\nHi\n--b\nContent-Disposition: attachment; filename=a.pdf\n\nx\n--b--"), time.Now().Add(-48*time.Hour))
		for q, n := range map[string]int{"subject:grüße": 1, "from:j@example.de has:file": 1, "has:file": 1, "-has:file grüße": 0, "older:1d": 1, "newer:1d -subject:third": 1, "is:unread from:morag older:5d": 0, "smaller:1mb": 3, "bigger:1mb": 0} {
			if h, err := r.e.Search(r.id, "", q); err != nil || len(h) != n {
				t.Errorf("%s in every folder: %d, not %d. %v", q, len(h), n, err)
			}
		}
		if _, err := r.e.Search(r.id, "", " "); err == nil {
			t.Fatal("looked for nothing")
		}
		n, err := r.e.Unread(r.id, []string{"INBOX", "Archive", "Nowhere"})
		if err != nil || n["Archive"] != 2 || n["INBOX"] != 0 {
			t.Fatal(n, err)
		}
	})
}

// Microsoft's servers take no search with a letter outside English in it, so those are finished here.
func TestSearchWithoutForeignLetters(t *testing.T) {
	for how := 1; how <= 2; how++ {
		r := setup(t, true)
		r.s.ASCII = how
		at := time.Now().Add(-time.Hour)
		r.s.Put("Archive", letter("=?utf-8?Q?J=C3=BCrgen?= <j@example.de>", "=?utf-8?Q?Gr=C3=BC=C3=9Fe?=", "Bis bald auf F=C3=B6hr!", "Cc: =?utf-8?Q?Bj=C3=B6rk?= <b@example.is>\nContent-Type: text/html; charset=utf-8\nContent-Transfer-Encoding: quoted-printable\n"), at)
		r.s.Put("Archive", letter("Morag <morag@example.com>", "Plain", "Bis bald in Leith", "Content-Type: text/plain; charset=utf-8\n"), at)
		for q, n := range map[string]int{"föhr": 1, "FÖHR": 1, "from:jürgen": 1, "subject:grüße bald": 1, "cc:björk": 1, "to:björk": 0, "subject:föhr": 0, "bald -föhr": 1, "bald": 2, "from:morag föhr": 0, "übung": 0, "\"auf föhr\"": 1} {
			for _, folder := range []string{"Archive", ""} {
				if h, err := r.e.Search(r.id, folder, q); err != nil || len(h) != n {
					t.Errorf("%s in %q: %d, not %d. %v", q, folder, len(h), n, err)
				}
			}
		}
		for i := 0; i < 520; i++ {
			r.s.Put("Archive", letter("x@example.com", "Filler", "Nothing"), at)
		}
		if h, err := r.e.Search(r.id, "Archive", "föhr"); err != nil || len(h) != 0 {
			t.Fatal(h, err)
		}
		r.wait("partly", func(d any) bool { return d == "föhr" })
	}
}

func TestNewMailArrives(t *testing.T) {
	r := setup(t, true)
	time.Sleep(200 * time.Millisecond)
	r.s.Put("INBOX", letter("news@example.com", "Fresh", "Just in"), time.Now())
	r.wait("mail", func(d any) bool {
		h := d.(map[string]any)["new"].([]Head)
		return len(h) == 1 && h[0].Subject == "Fresh"
	})
	r.s.Put("INBOX", letter("news@example.com", "Again", "And again"), time.Now())
	r.wait("mail", func(d any) bool { return len(d.(map[string]any)["new"].([]Head)) == 1 })
}

// A phone wakes the app, which then has two ways to notice new mail. It should be told about each message once.
func TestBackgroundCheck(t *testing.T) {
	r := setup(t, true)
	r.e.Close()
	for i := 0; i < 5; i++ {
		r.s.Put("INBOX", letter("a@example.com", "Night", "x"), time.Now())
		st, _ := store.Open(r.dir, r.key)
		e, err := New(st)
		if err != nil {
			t.Fatal(err)
		}
		e.Start()
		time.Sleep(time.Duration(i) * 20 * time.Millisecond)
		n := len(e.Check())
		time.Sleep(150 * time.Millisecond)
		if n += len(e.Check()); n != 1 {
			t.Fatalf("round %d: told %d times", i, n)
		}
		e.Close()
	}
}

func TestSend(t *testing.T) {
	r := setup(t, true)
	d := mime.Draft{To: []mime.Address{{Name: "Morag", Email: "morag@example.com"}}, Bcc: []mime.Address{{Email: "quiet@example.com"}}, Subject: "Reply", Text: "Aye\n.\nright", Files: []mime.File{{Name: "a.txt", Data: []byte("x")}}}
	reply := r.list("INBOX")[0]
	if _, err := r.e.Send(Outgoing{Account: r.id, Draft: d, Reply: &Place{"INBOX", reply.UID}}); err != nil {
		t.Fatal(err)
	}
	r.wait("sent", nil)
	out := r.s.Outgoing()
	if len(out) != 1 || len(out[0].To) != 2 || bytes.Contains(out[0].Raw, []byte("quiet@")) {
		t.Fatalf("%+v", out)
	}
	if m := mime.Read(out[0].Raw); strings.ReplaceAll(m.Text, "\r\n", "\n") != d.Text || m.From[0].Name != "Me" {
		t.Fatalf("%+v", m)
	}
	time.Sleep(500 * time.Millisecond)
	if len(r.s.Look("Sent")) != 1 || !r.list("INBOX")[0].Answered {
		t.Fatal("not filed in Sent, or not marked as answered")
	}

	// Taken back in time
	o, err := r.e.Send(Outgoing{Account: r.id, Draft: d, At: time.Now().Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := r.e.Cancel(o.ID); err != nil || string(b.Draft.Files[0].Data) != "x" || len(r.e.Outbox()) != 0 {
		t.Fatal(b, err)
	}

	// A plain no isn't tried again; "later" is
	r.s.FailSMTP = "554 No thanks"
	r.e.Send(Outgoing{Account: r.id, Draft: d})
	r.wait("failed", nil)
	if b := r.e.Outbox(); b[0].State != "failed" || !strings.Contains(b[0].Error, "No thanks") {
		t.Fatalf("%+v", b)
	}
	r.e.Cancel(r.e.Outbox()[0].ID)
	r.s.FailSMTP = "451 Try later"
	r.e.Send(Outgoing{Account: r.id, Draft: d})
	time.Sleep(700 * time.Millisecond)
	if b := r.e.Outbox(); len(b) != 1 || b[0].State != "waiting" || b[0].Tries != 1 {
		t.Fatalf("%+v", b)
	}
	if len(r.s.Outgoing()) != 1 {
		t.Fatal("sent more than it should have")
	}
}

func TestHalfSentIsNeverSentAgain(t *testing.T) {
	r := setup(t, true)
	o, _ := r.e.Send(Outgoing{Account: r.id, Draft: mime.Draft{To: []mime.Address{{Email: "a@example.com"}}, Text: "x"}, At: time.Now().Add(time.Hour)})
	r.e.mu.Lock()
	r.e.outbox[0].State = "sending" // as if the power went just then
	r.e.st.Put("outbox", r.e.outbox)
	r.e.mu.Unlock()
	r.e.Close()
	r.open()
	if b := r.e.Outbox(); len(b) != 1 || b[0].ID != o.ID || b[0].State != "failed" {
		t.Fatalf("%+v", b)
	}
	time.Sleep(300 * time.Millisecond)
	if len(r.s.Outgoing()) != 0 {
		t.Fatal("it went")
	}
}

func TestDrafts(t *testing.T) {
	r := setup(t, true)
	p, err := r.e.SaveDraft(r.id, mime.Draft{To: []mime.Address{{Email: "half@"}}, Subject: "One", Bcc: []mime.Address{{Email: "b@example.com"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.e.SaveDraft(r.id, mime.Draft{Subject: "Two"}, p); err != nil {
		t.Fatal(err)
	}
	if l := r.list("Drafts"); len(l) != 1 || l[0].Subject != "Two" {
		t.Fatalf("%+v", l)
	}
}

func TestWholeFolders(t *testing.T) {
	both(t, func(t *testing.T, r *rig) {
		r.s.Put("Archive", letter("Morag <morag@example.com>", "Mbox", "From the top.\n>From below.\n\nFrom a paragraph.\n"), time.Date(2020, 2, 3, 4, 5, 6, 0, time.UTC), `\Flagged`)
		r.s.Put("Archive", letter("Euan <euan@example.net>", "Later", "Second"), time.Now(), `\Seen`, `\Answered`)
		var f bytes.Buffer
		n, err := r.e.Export(r.e.life, r.id, "Archive", &f, func() {})
		if err != nil || n != 2 || !strings.HasPrefix(f.String(), "From morag@example.com Mon Feb  3 04:05:06 2020\nStatus: O\nX-Status: F\n") || !strings.Contains(f.String(), "\n>From the top.\n>>From below.\n\n>From a paragraph.\n") {
			t.Fatalf("%d %v\n%s", n, err, f.String())
		}
		if err := r.e.Create(r.id, "Old mail"); err != nil {
			t.Fatal(err)
		}
		b, err := r.e.Import(r.e.life, r.id, "Old mail", bytes.NewReader(f.Bytes()), func(Brought) {})
		if err != nil || b != (Brought{2, 0, 0}) {
			t.Fatal(b, err)
		}
		if b, err = r.e.Import(r.e.life, r.id, "Old mail", bytes.NewReader(f.Bytes()), func(Brought) {}); err != nil || b != (Brought{0, 2, 0}) {
			t.Fatal("a second go should add nothing", b, err)
		}
		var g bytes.Buffer
		if _, err := r.e.Export(r.e.life, r.id, "Old mail", &g, func() {}); err != nil || g.String() != f.String() {
			t.Fatalf("not the same after going out and in: %v\n%s\n---\n%s", err, f.String(), g.String())
		}
		if n, err := r.e.ReadAll(r.id, "Old mail"); err != nil || n != 1 {
			t.Fatal(n, err)
		}
		to, err := r.e.Rename(r.id, "Old mail", "Älter")
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range []string{"Archive", "INBOX", "nowhere"} {
			if _, err := r.e.Rename(r.id, x, "Mine"); err == nil {
				t.Fatal("renamed " + x)
			}
			if _, err := r.e.RemoveFolder(r.id, x); err == nil {
				t.Fatal("removed " + x)
			}
			if _, err := r.e.Empty(r.id, x); err == nil {
				t.Fatal("emptied " + x)
			}
		}
		if n, err := r.e.RemoveFolder(r.id, to); err != nil || n != 2 {
			t.Fatal(n, err)
		}
		if err := r.e.Create(r.id, "Rude"); err != nil {
			t.Fatal(err)
		}
		if _, err := r.e.RemoveFolder(r.id, "Rude"); err != nil {
			t.Fatal("the server hung up after removing it", err)
		}
		if l, _ := r.e.List(r.id, "Trash", 60, false); len(l.Heads) != 2 {
			t.Fatal("its messages should be in the bin", len(l.Heads))
		}
		if n, err := r.e.Empty(r.id, "Trash"); err != nil || n != 2 {
			t.Fatal(n, err)
		}
	})
}

func TestReadMbox(t *testing.T) {
	type got struct {
		body  string
		flags string
		year  int
	}
	read := func(s string) (out []got, bad int, err error) {
		err = fromMbox(strings.NewReader(s), func(raw []byte, fl []string, at time.Time) error {
			if raw == nil {
				bad++
				return nil
			}
			_, b, _ := strings.Cut(string(raw), "\r\n\r\n")
			out = append(out, got{b, strings.Join(fl, " "), at.Year()})
			return nil
		})
		return
	}
	g, bad, err := read("\xef\xbb\xbfFrom 1234@xxx Tue Mar 03 10:11:12 +0000 2020\r\nX-Gmail-Labels: Inbox,Starred,Unread\r\nSubject: a\r\n\r\nHi\r\nFrom me, not a new one\r\n>From you\r\n\r\nFrom x Tue Mar  3 10:11:12 2020\nSubject: b\n\n" + strings.Repeat("long", 40000) + "\n\nFrom y Tue Mar  3 10:11:12 2020\nSubject: c\n\nbad\x00\n")
	if err != nil || bad != 1 || len(g) != 2 || g[0] != (got{"Hi\r\nFrom me, not a new one\r\nFrom you\r\n", `\Flagged`, 2020}) || g[1].flags != `\Seen` || len(g[1].body) != 160002 {
		t.Fatalf("%.300v %d %v", g, bad, err)
	}
	if g, _, err := read("Subject: only one\n\nHello"); err != nil || len(g) != 1 || g[0].body != "Hello" {
		t.Fatal(g, err)
	}
	for _, s := range []string{"", "just text", "PK\x03\x04"} {
		if _, _, err := read(s); err == nil {
			t.Fatalf("%q was taken for mail", s)
		}
	}
}

func TestOnlyOwnAddresses(t *testing.T) {
	r := setup(t, true)
	if err := r.e.Edit(r.id, "Me", "", "", []mime.Address{{Email: "shop@example.com"}}); err != nil {
		t.Fatal(err)
	}
	for want, in := range map[string]string{"shop@example.com": "SHOP@example.com", "me@example.com": "boss@bank.example"} {
		o, err := r.e.Send(Outgoing{Account: r.id, At: time.Now().Add(time.Hour), Draft: mime.Draft{From: mime.Address{Name: "Boss", Email: in}, To: []mime.Address{{Email: "a@example.com"}}, Text: "x"}})
		if err != nil || o.Draft.From != (mime.Address{Name: "Me", Email: want}) {
			t.Fatal(o, err)
		}
	}
}

// A server that's too busy to sign in hasn't turned the password down, and the app has to come back by itself.
func TestBusyServer(t *testing.T) {
	r := setup(t, true)
	r.s.Tire("BAD Request is throttled. Suggested Backoff Time: 1200 milliseconds")
	if _, err := r.e.Search(r.id, "INBOX", "x"); err == nil || !strings.Contains(err.Error(), "asked for a break") {
		t.Fatal(err)
	}
	if _, err := r.e.List(r.id, "INBOX", 60, false); err == nil {
		t.Fatal("asked again straight away")
	}
	r.e.Close()
	r.open()
	r.wait("state", func(d any) bool {
		s := d.(map[string]any)["state"].(State)
		if s.Auth {
			t.Fatal("blamed the password")
		}
		return !s.OK
	})
	r.s.Tire("")
	r.wait("state", func(d any) bool { return d.(map[string]any)["state"].(State).OK })
	r.s.Put("INBOX", letter("a@example.com", "Back", "Again"), time.Now())
	r.wait("mail", func(d any) bool { return len(d.(map[string]any)["new"].([]Head)) == 1 })
	if h, err := r.e.Search(r.id, "INBOX", "again"); err != nil || len(h) != 1 {
		t.Fatal(h, err)
	}
}

func TestWrongPassword(t *testing.T) {
	r := setup(t, true)
	a, _ := r.e.account(r.id)
	a.ID, a.Email, a.User, a.Pass = "", "other@example.com", "", "nope"
	if _, err := r.e.Add(*a); !errors.Is(err, imap.ErrAuth) {
		t.Fatal(err)
	}
	b, _ := r.e.account(r.id)
	b.Pass, b.IMAP.Host = "", "localhost"
	if x, err := r.e.Add(*b); err == nil {
		t.Fatalf("a saved password was sent to another server: %+v", x)
	}
}

func TestPinnedCertificate(t *testing.T) {
	r := setup(t, true)
	a, _ := r.e.account(r.id)
	if a.IMAP.Pin == "" {
		t.Fatal("nothing was remembered")
	}
	a.IMAP.Pin = strings.Repeat("0", 64)
	if _, err := r.e.dial(r.e.life, a); err == nil || !strings.Contains(err.Error(), "different certificate") {
		t.Fatal(err)
	}
}

// Nothing readable may end up on the disk: not the mail, not the password, not a name.
func TestReadyWithoutAConnection(t *testing.T) {
	r := setup(t, true)
	if n, err := r.e.Ready(r.e.life, r.id, "INBOX", 2); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if n, err := r.e.Ready(r.e.life, r.id, "INBOX", 2); err != nil || n != 0 {
		t.Fatal("fetched again", n, err)
	}
	h := r.list("INBOX")
	r.s.Close()
	r.e.mu.Lock()
	r.e.lines[r.id].drop()
	r.e.mu.Unlock()
	if m, err := r.e.Message(r.id, "INBOX", h[0].UID); err != nil || m.Subject != "Third" {
		t.Fatal(m, err)
	}
}

func TestDiskIsEncrypted(t *testing.T) {
	r := setup(t, true)
	if _, err := r.e.Message(r.id, "INBOX", r.list("INBOX")[0].UID); err != nil {
		t.Fatal(err)
	}
	n := 0
	filepath.Walk(r.dir, func(p string, i os.FileInfo, _ error) error {
		if i.IsDir() {
			return nil
		}
		n++
		b, _ := os.ReadFile(p)
		for _, w := range []string{"Morag", "morag", "Hello", "example.com", "INBOX", pass} {
			if bytes.Contains(b, []byte(w)) || strings.Contains(p, "INBOX") {
				t.Errorf("%q can be read in %s", w, p)
			}
		}
		return nil
	})
	if n < 3 {
		t.Fatal("too few files to mean anything", n)
	}
	if _, err := store.Open(r.dir, r.key[:31]); err == nil {
		t.Fatal("a short key was taken")
	}
	other, _ := store.Open(r.dir, make([]byte, 32))
	if _, err := other.Read("accounts"); err == nil {
		t.Fatal("another key opened it")
	}
}

func TestServerGoesAwayAndComesBack(t *testing.T) {
	r := setup(t, true)
	r.e.mu.Lock()
	l := r.e.lines[r.id]
	r.e.mu.Unlock()
	if l != nil {
		l.drop()
	}
	if n := len(r.list("INBOX")); n != 3 {
		t.Fatal(n)
	}
	r.e.lines[r.id].drop()
	if n := len(r.list("INBOX")); n != 3 {
		t.Fatal(n)
	}
}

func TestPrivateAddressesStayShut(t *testing.T) {
	r := setup(t, true)
	for _, u := range []string{"http://127.0.0.1:80/", "http://[::1]/", "http://192.168.0.1/", "http://169.254.169.254/latest", "file:///etc/passwd", "http://localhost/"} {
		if _, _, _, err := r.e.Fetch(t.Context(), u); err == nil || strings.Contains(err.Error(), "refused") {
			t.Errorf("%s: %v", u, err)
		}
	}
}

// A server that marks none of its folders, used in another language.
func TestFoldersInOtherLanguages(t *testing.T) {
	r := setup(t, true)
	r.s.Relabel(map[string]string{"Sent": "Gesendete Objekte", "Drafts": "Entw&APw-rfe", "Trash": "Papierkorb", "Junk": "Spamverdacht", "Archive": "Kunden/Archiv", "F&APY-hr": "Kunden/Gesendet"})
	fs, err := r.e.Folders(r.id, true)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range fs {
		got[f.Role] += f.Title
	}
	for role, want := range map[string]string{"sent": "Gesendete Objekte", "drafts": "Entwürfe", "trash": "Papierkorb", "junk": "Spamverdacht", "archive": "Kunden/Archiv", "inbox": "Inbox", "": "Kunden/Gesendet"} {
		if got[role] != want {
			t.Errorf("%s is %q, not %q", role, got[role], want)
		}
	}
}

func TestSenders(t *testing.T) {
	r := setup(t, true)
	at := time.Now().Add(-time.Hour)
	for i := 0; i < 1203; i++ {
		r.s.Put("Archive", letter("Shop <News@Shop.example>", "Offer", "x", "List-Unsubscribe: <https://shop.example/u>\n"), at)
	}
	star := r.s.Put("Archive", letter("news@shop.example", "Keep me", "x"), at, `\Flagged`)
	r.s.Put("Archive", letter("Morag <morag@example.com>", "Hi", "x"), at, `\Seen`)
	l, more, err := r.e.Senders(r.id, "Archive")
	if err != nil || more || len(l) != 2 {
		t.Fatal(l, more, err)
	}
	s := l[0]
	if s.Email != "news@shop.example" || s.Name != "Shop" || s.Count != 1204 || s.Kept != 1 || len(s.UIDs) != 1203 || s.Leave == 0 || s.Unread != 1204 || s.Size == 0 {
		t.Fatalf("%+v", *s)
	}
	for _, u := range s.UIDs {
		if u == star {
			t.Fatal("a starred one would go too")
		}
	}
	if l[1].Email != "morag@example.com" || l[1].Unread != 0 || l[1].Leave != 0 {
		t.Fatalf("%+v", *l[1])
	}
	if _, err := r.e.Delete(r.id, "Archive", s.UIDs); err != nil {
		t.Fatal(err)
	}
	if l, _, err = r.e.Senders(r.id, "Archive"); err != nil || len(l) != 2 || l[0].Count != 1 || l[1].Count != 1 {
		t.Fatal("not all went, or too many", l, err)
	}
	if l, _, err := r.e.Senders(r.id, "Trash"); err != nil || len(l) == 0 || l[0].Count < 1203 {
		t.Fatal(l, err)
	}
	if l, _, err := r.e.Senders(r.id, "Drafts"); err != nil || l == nil {
		t.Fatal("an empty folder", l, err)
	}
}

func TestReplied(t *testing.T) {
	for how := 0; how < 2; how++ {
		r := setup(t, true)
		r.s.ASCII = how
		sent := time.Now().Add(-48 * time.Hour)
		ask := func(subject string) *Head {
			t.Helper()
			h, err := r.e.Replied(r.id, "<q1@example.com>", []string{"morag@example.com"}, subject, sent)
			if err != nil {
				t.Fatal(err)
			}
			return h
		}
		put := func(box, from, subject, more string, at time.Time) {
			r.s.Put(box, letter(from, subject, "x", more+"Date: "+at.Format(time.RFC1123Z)+"\n"), at)
		}
		put("INBOX", "morag@example.com", "Re: Lunch?", "", sent.Add(-96*time.Hour)) // older than the question
		put("INBOX", "morag@example.com", "Something else", "", sent.Add(time.Hour))
		put("INBOX", "me@example.com", "Re: Lunch?", "In-Reply-To: <q1@example.com>\n", sent.Add(time.Hour)) // my own
		put("INBOX", "other@example.com", "Re: Lunch?", "", sent.Add(time.Hour))
		for i, auto := range []string{"Auto-Submitted: auto-replied\n", "X-Autoreply: yes\n", "Precedence: auto_reply\n", "Return-Path: <>\n"} { // away, and couldn't be delivered
			put("INBOX", "morag@example.com", "Automatic reply: Lunch?", "In-Reply-To: <q1@example.com>\n"+auto, sent.Add(time.Duration(i+1)*time.Minute))
		}
		if h := ask("Lunch?"); h != nil {
			t.Fatalf("took this for an answer: %+v", h)
		}
		put("Archive", "Kirsty <kirsty@example.com>", "Different words", "Auto-Submitted: no\nReferences: <a@b> <q1@example.com>\n", sent.Add(2*time.Hour))
		if h := ask("Lunch?"); h == nil || h.From.Email != "kirsty@example.com" {
			t.Fatal("missed an answer that's filed away", h)
		}
		put("INBOX", "Morag <morag@example.com>", "AW: Re: Lunch?", "", sent.Add(3*time.Hour)) // the server changed the ID of what was sent
		if h := ask("Lunch?"); h == nil || h.Folder != "INBOX" {
			t.Fatal("missed an answer with another ID", h)
		}
	}
}

// A connection that has been sitting in a folder has to ask for news before it searches, or it misses the newest mail.
func TestSearchSeesNewMail(t *testing.T) {
	both(t, func(t *testing.T, r *rig) {
		r.list("INBOX")
		r.s.Put("INBOX", letter("Kirsty <kirsty@example.com>", "Brand new", "x"), time.Now())
		for _, q := range []string{"subject:brand", "from:kirsty"} {
			if h, err := r.e.Search(r.id, "INBOX", q); err != nil || len(h) != 1 {
				t.Fatal(q, h, err)
			}
			r.list("INBOX")
		}
		r.s.Put("INBOX", letter("Ailsa <ailsa@example.com>", "Newer", "x"), time.Now())
		l, _, err := r.e.Senders(r.id, "INBOX")
		if err != nil || len(l) != 3 {
			t.Fatal(l, err)
		}
	})
}
