package engine

import (
	"fmt"
	"io"
	"math/rand"
	"net"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
)

func TestRenumberedFolder(t *testing.T) {
	both(t, func(t *testing.T, r *rig) {
		l := r.list("INBOX")
		first := l[len(l)-1]
		if first.Subject != "First" {
			t.Fatal(first.Subject)
		}
		r.s.Renumber("INBOX")
		r.e.with(r.id, "", false, func(c *imap.Client) error { c.Selected = ""; return nil })
		u := []uint32{first.UID} // now the number of Third
		if _, err := r.e.Move(r.id, "INBOX", u, "", "trash"); err == nil || !strings.Contains(err.Error(), "changed on the server") {
			t.Fatal("moved by an old number:", err)
		}
		if err := r.e.Mark(r.id, "INBOX", u, "starred", true); err == nil {
			t.Fatal("marked by an old number")
		}
		for _, m := range r.s.Look("INBOX") {
			if strings.Contains(strings.Join(m.Flags, " "), "Flagged") {
				t.Fatal("the wrong message was starred")
			}
		}
		r.e.List(r.id, "INBOX", 60, false)
		for _, h := range r.list("INBOX") {
			if h.Subject == "First" {
				if _, err := r.e.Move(r.id, "INBOX", []uint32{h.UID}, "", "trash"); err != nil {
					t.Fatal(err)
				}
			}
		}
		if m := r.s.Look("Trash"); len(m) != 1 || !strings.Contains(string(m[0].Raw), "Subject: First") {
			t.Fatal("after a refresh it should work", len(m))
		}
	})
}

// shaky passes a connection on, and cuts it after a while when it's told to.
func shaky(t *testing.T, to int, bad *int64, rnd func(int) int) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			a, err := l.Accept()
			if err != nil {
				return
			}
			b, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", to))
			if err != nil {
				a.Close()
				return
			}
			left := int64(1 << 40)
			if atomic.LoadInt64(bad) > 0 {
				left = int64(1500 + rnd(9000)) // the first 1500 or so are the secure greeting
			}
			pass := func(w, r net.Conn) {
				defer a.Close()
				defer b.Close()
				buf := make([]byte, 700)
				for {
					n, err := r.Read(buf)
					if n > 0 {
						k := int64(n)
						if over := atomic.AddInt64(&left, -k); over < 0 {
							w.Write(buf[:max(0, k+over)])
							return
						}
						w.Write(buf[:n])
					}
					if err != nil {
						if err != io.EOF {
							return
						}
						return
					}
				}
			}
			go pass(a, b)
			go pass(b, a)
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

// On a line that keeps breaking, nothing may be lost, nothing sent twice, and afterwards the app and the server agree.
func TestShakyLine(t *testing.T) {
	seeds, steps := []int64{1, 2, 3}, 60
	if s := os.Getenv("SHAKY"); s != "" { // SHAKY=100-140 tries many more
		a, b, _ := strings.Cut(s, "-")
		from, _ := strconv.Atoi(a)
		to, _ := strconv.Atoi(b)
		seeds = nil
		for i := from; i <= to; i++ {
			seeds = append(seeds, int64(i))
		}
	}
	for _, seed := range seeds {
		for _, plus := range []bool{true, false} {
			t.Run(fmt.Sprintf("%d %v", seed, plus), func(t *testing.T) {
				t.Parallel()
				r := setup(t, plus)
				rnd := rand.New(rand.NewSource(seed))
				var bad int64
				cuts := rand.New(rand.NewSource(seed + 1))
				mu := make(chan bool, 1)
				cut := func(n int) int { mu <- true; defer func() { <-mu }(); return cuts.Intn(n) }
				im, sm := shaky(t, r.s.IMAP, &bad, cut), shaky(t, r.s.SMTP, &bad, cut)
				r.e.Remove(r.id)
				a, err := r.e.Add(Account{Provider: "other", Name: "Me", Email: "me@example.com", Pass: pass, Sign: "password", IMAP: imap.Server{Host: "127.0.0.1", Port: im, Security: "tls"}, SMTP: imap.Server{Host: "127.0.0.1", Port: sm, Security: "tls"}})
				if err != nil {
					t.Fatal(err)
				}
				r.id = a.ID
				for i := 0; i < 20; i++ {
					r.s.Put("INBOX", letter("a@example.com", fmt.Sprintf("Mail-%d-", i), "x"), time.Now())
				}
				r.e.List(r.id, "INBOX", 60, false)
				r.e.Folders(r.id, true)
				go func() { // nobody may block the engine by not listening
					for range r.ev {
					}
				}()
				atomic.StoreInt64(&bad, 1)
				r.e.with(r.id, "", true, func(c *imap.Client) error { c.Drop(); return nil })
				boxes, sent := []string{"INBOX", "Archive", "Junk"}, 0
				asked := map[string]string{} // what became of each message that was sent
				for i := 0; i < steps; i++ {
					box := boxes[rnd.Intn(len(boxes))]
					l, err := r.e.List(r.id, box, 60, rnd.Intn(2) == 0)
					if err != nil || len(l.Heads) == 0 {
						continue
					}
					h := l.Heads[rnd.Intn(len(l.Heads))]
					switch rnd.Intn(6) {
					case 0, 1:
						to := boxes[rnd.Intn(len(boxes))]
						if to != box {
							r.e.Move(r.id, box, []uint32{h.UID}, to, "")
						}
					case 2:
						r.e.Mark(r.id, box, []uint32{h.UID}, "starred", rnd.Intn(2) == 0)
					case 3:
						r.e.Message(r.id, box, h.UID)
					case 4:
						r.e.Search(r.id, box, "x")
					case 5:
						n := fmt.Sprintf("Out-%d-", sent)
						sent++
						if o, err := r.e.Send(Outgoing{Account: r.id, Draft: mime.Draft{To: []mime.Address{{Email: "you@example.com"}}, Subject: n, Text: strings.Repeat("y ", rnd.Intn(4000))}}); err == nil {
							asked[n] = o.ID
						}
					}
				}
				atomic.StoreInt64(&bad, 0)
				time.Sleep(50 * time.Millisecond)
				r.e.with(r.id, "", true, func(c *imap.Client) error { c.Drop(); return nil })
				for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) { // what's waiting goes; what may have gone stays, and says so
					busy := false
					for _, o := range r.e.Outbox() {
						if o.State != "failed" {
							busy = true
							r.e.mu.Lock()
							for _, x := range r.e.outbox {
								if x.ID == o.ID && x.State == "waiting" {
									x.At = time.Now()
								}
							}
							r.e.mu.Unlock()
							r.e.nudge()
						}
					}
					if !busy {
						break
					}
					if time.Now().After(end) {
						t.Fatalf("still waiting: %+v", r.e.Outbox())
					}
				}
				stuck := map[string]string{}
				for _, o := range r.e.Outbox() {
					stuck[o.ID] = o.Error
				}
				for n, id := range asked {
					k := 0
					for _, m := range r.s.Outgoing() {
						if strings.Contains(string(m.Raw), "Subject: "+n) {
							k++
						}
					}
					if why, held := stuck[id]; k > 1 || k == 0 && !held || held && !strings.Contains(why, "may") {
						t.Errorf("%s went %d times, held back: %v %q", n, k, held, why)
					}
				}
				where := map[string][]string{}
				for _, b := range append(boxes, "Trash", "Sent", "Drafts") {
					for _, m := range r.s.Look(b) {
						s := string(m.Raw)
						if i := strings.Index(s, "Subject: Mail-"); i >= 0 && !strings.Contains(strings.Join(m.Flags, " "), "Deleted") {
							s = strings.Fields(s[i:])[1]
							where[s] = append(where[s], b)
						}
					}
				}
				for i := 0; i < 20; i++ {
					if n := fmt.Sprintf("Mail-%d-", i); len(where[n]) == 0 {
						t.Errorf("%s is lost", n)
					} else if plus && len(where[n]) > 1 {
						t.Errorf("%s is in %v", n, where[n])
					}
				}
				for _, b := range boxes {
					l, err := r.e.List(r.id, b, 60, false)
					if err != nil {
						t.Fatal(err)
					}
					want := map[uint32]string{}
					for _, m := range r.s.Look(b) {
						want[m.UID] = strings.Join(m.Flags, " ")
					}
					for _, h := range l.Heads {
						f, ok := want[h.UID]
						if !ok || h.Starred != strings.Contains(f, "Flagged") || h.Seen != strings.Contains(f, "Seen") {
							t.Errorf("%s %d: the app and the server don't agree (%v, %q)", b, h.UID, ok, f)
						}
						delete(want, h.UID)
					}
					for u, f := range want {
						if !strings.Contains(f, "Deleted") {
							t.Errorf("%s %d isn't in the list", b, u)
						}
					}
				}
			})
		}
	}
}
