package engine

import (
	"net"
	"testing"

	"github.com/Edx-X11/Thistle-Mail/internal/fake"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
)

func TestBridgeMoves(t *testing.T) {
	r := setup(t, true)
	other, err := fake.New("me@example.com", pass, true) // the same answers, another certificate
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	shut := l.Addr().(*net.TCPAddr).Port
	l.Close()
	i, s := bridgeIMAP, bridgeSMTP
	t.Cleanup(func() { r.e.Close(); bridgeIMAP, bridgeSMTP = i, s })
	bridgeIMAP, bridgeSMTP = []int{shut, other.IMAP, r.s.IMAP}, []int{shut, other.SMTP, r.s.SMTP}
	move := func(in, out int, provider string) {
		r.e.mu.Lock()
		for _, a := range r.e.accounts {
			a.Provider, a.IMAP.Port, a.SMTP.Port = provider, in, out
		}
		if l := r.e.lines[r.id]; l != nil {
			l.drop()
			delete(r.e.lines, r.id)
		}
		r.e.mu.Unlock()
	}
	move(shut, shut, "other")
	if _, err := r.e.Search(r.id, "INBOX", "first"); err == nil {
		t.Fatal("went looking for a server that isn't Bridge")
	}
	for _, in := range [][2]int{{shut, shut}, {other.IMAP, other.SMTP}} { // gone, or someone else is there now
		move(in[0], in[1], "proton")
		if h, err := r.e.Search(r.id, "INBOX", "first"); err != nil || len(h) != 1 {
			t.Fatal(h, err)
		}
		if _, err := r.e.Send(Outgoing{Account: r.id, Draft: mime.Draft{To: []mime.Address{{Email: "you@example.com"}}, Subject: "Moved", Text: "Hi"}}); err != nil {
			t.Fatal(err)
		}
		r.wait("sent", nil)
		if a, _ := r.e.account(r.id); a.IMAP.Port != r.s.IMAP || a.SMTP.Port != r.s.SMTP {
			t.Fatal("didn't remember where it went", a.IMAP, a.SMTP)
		}
	}
	if len(r.s.Outgoing()) != 2 || len(other.Outgoing()) != 0 {
		t.Fatal("something went to a stranger")
	}
}
