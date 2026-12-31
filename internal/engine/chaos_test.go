package engine

import (
	"fmt"
	"io"
	"math/rand"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
)

// cutter passes a connection on, and when it's wild cuts it after a random number of bytes, in either direction.
func cutter(t *testing.T, to int, wild *atomic.Bool) int {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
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
			b, err := net.Dial("tcp4", fmt.Sprintf("127.0.0.1:%d", to))
			if err != nil {
				a.Close()
				continue
			}
			end := func() { a.Close(); b.Close() }
			pass := func(w io.Writer, r io.Reader) {
				defer end()
				if wild.Load() && rand.Intn(3) > 0 {
					io.CopyN(w, r, int64(1200+rand.Intn(9000)))
					return
				}
				io.Copy(w, r)
			}
			go pass(a, b)
			go pass(b, a)
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

// Connections break at any moment. No message may be lost, and none may go out twice.
func TestConnectionsThatBreak(t *testing.T) {
	both(t, func(t *testing.T, r *rig) {
		var wild atomic.Bool
		a, _ := r.e.account(r.id)
		a.ID, a.Email, a.User, a.Files = "", "me@example.com", "me@example.com", true
		if err := r.e.Remove(r.id); err != nil {
			t.Fatal(err)
		}
		a.IMAP = imap.Server{Host: "127.0.0.1", Port: cutter(t, r.s.IMAP, &wild), Security: "tls"}
		a.SMTP = imap.Server{Host: "127.0.0.1", Port: cutter(t, r.s.SMTP, &wild), Security: "tls"}
		x, err := r.e.Add(*a)
		if err != nil {
			t.Fatal(err)
		}
		const many = 40
		for i := 0; i < many; i++ {
			r.s.Put("INBOX", letter("a@example.com", fmt.Sprintf("Keep %d", i), "x"), time.Now())
		}
		wild.Store(true)
		var wg sync.WaitGroup
		broke := int64(0)
		for w := 0; w < 3; w++ { // three things at once, as in the app
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				rnd := rand.New(rand.NewSource(int64(w)))
				boxes := []string{"INBOX", "Archive", "F&APY-hr"}
				for i := 0; i < 40; i++ {
					from, to := boxes[rnd.Intn(3)], boxes[rnd.Intn(3)]
					l, err := r.e.List(x.ID, from, 60, rnd.Intn(4) == 0)
					if err != nil {
						atomic.AddInt64(&broke, 1)
						continue
					}
					if len(l.Heads) == 0 {
						continue
					}
					u := []uint32{l.Heads[rnd.Intn(len(l.Heads))].UID}
					switch rnd.Intn(4) {
					case 0:
						_, err = r.e.Message(x.ID, from, u[0])
					case 1:
						err = r.e.Mark(x.ID, from, u, "starred", rnd.Intn(2) == 0)
					default:
						if from != to {
							_, err = r.e.Move(x.ID, from, u, to, "")
						}
					}
					if err != nil {
						atomic.AddInt64(&broke, 1)
					}
				}
			}(w)
		}
		for i := 0; i < 25; i++ {
			if _, err := r.e.Send(Outgoing{Account: x.ID, Draft: mime.Draft{To: []mime.Address{{Email: "b@example.com"}}, Subject: fmt.Sprintf("Once %d", i), Text: strings.Repeat("words ", 400)}}); err != nil {
				t.Fatal(err)
			}
		}
		stop := time.Now().Add(20 * time.Second)
		for { // no need to wait as long between tries as people do
			r.e.mu.Lock()
			left := 0
			for _, o := range r.e.outbox {
				if o.State != "failed" {
					left++
				}
				if o.State == "waiting" {
					o.At, o.Tries = time.Now(), 1
				}
			}
			r.e.mu.Unlock()
			r.e.nudge()
			if left == 0 {
				break
			}
			if time.Now().After(stop) {
				wild.Store(false)
			}
			if time.Now().After(stop.Add(20 * time.Second)) {
				t.Fatalf("%d messages never went", left)
			}
			time.Sleep(20 * time.Millisecond)
		}
		wg.Wait()
		wild.Store(false)

		times := map[string]int{}
		for _, b := range []string{"INBOX", "Archive", "F&APY-hr", "Trash"} {
			for _, m := range r.s.Look(b) {
				h, _ := mime.Split(m.Raw)
				times[h.Get("Subject")]++
			}
		}
		twice := 0
		for i := 0; i < many; i++ {
			switch n := times[fmt.Sprintf("Keep %d", i)]; {
			case n == 0:
				t.Errorf("message %d is gone", i)
			case n > 1:
				twice++
			}
		}
		if r.s.Plus && twice > 0 {
			t.Errorf("%d messages are there twice", twice)
		}
		went := map[string]int{}
		for _, m := range r.s.Outgoing() {
			h, _ := mime.Split(m.Raw)
			went[h.Get("Subject")]++
		}
		unsure := map[string]bool{}
		for _, o := range r.e.Outbox() {
			unsure[o.Draft.Subject] = true
			if !strings.Contains(o.Error, "may have been sent") {
				t.Errorf("%s failed with %q", o.Draft.Subject, o.Error)
			}
		}
		for i := 0; i < 25; i++ {
			s := fmt.Sprintf("Once %d", i)
			if went[s] > 1 || went[s] == 0 && !unsure[s] {
				t.Errorf("%s went %d times", s, went[s])
			}
		}
		t.Logf("%d things broke off, %d copies left over, %d sendings left for a person to look at", broke, twice, len(unsure))
	})
}
