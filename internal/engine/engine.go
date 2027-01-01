// Package engine is the mail client without its window: accounts, folders, messages, sending and watching for mail.
// Everything happens on this device, straight to the mail providers. There is no Thistle Mail server.
package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
	"github.com/Edx-X11/Thistle-Mail/internal/old"
	"github.com/Edx-X11/Thistle-Mail/internal/smtp"
	"github.com/Edx-X11/Thistle-Mail/internal/store"
)

type Account struct {
	ID        string      `json:"id"`
	Provider  string      `json:"provider"`
	Name      string      `json:"name"`
	Email     string      `json:"email"`
	User      string      `json:"user"`
	Pass      string      `json:"pass,omitempty"`
	Sign      string      `json:"sign"`
	IMAP      imap.Server `json:"imap"`
	SMTP      imap.Server `json:"smtp"`
	Signature string      `json:"signature"`
	Color     string      `json:"color"`
	Files     bool        `json:"files"`
	Refresh   string      `json:"refresh,omitempty"`
	Client    string      `json:"client,omitempty"`
	Secret    string      `json:"secret,omitempty"`
	Web       string      `json:"web,omitempty"`
	// Others are more addresses that belong to the account, to send from
	Others []mime.Address `json:"others,omitempty"`
	// Send is how mail leaves: empty is the outgoing server, "graph" is Microsoft Graph, "off" is not at all yet
	Send        string `json:"send,omitempty"`
	SendRefresh string `json:"sendRefresh,omitempty"`
}

// Public is the account without its secrets, for the page.
func (a Account) Public() Account {
	a.Pass, a.Refresh, a.Secret, a.SendRefresh = "", "", "", ""
	return a
}

type Event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type Engine struct {
	st  *store.Store
	web *http.Client // never reaches this computer or the home network

	mu       sync.Mutex
	accounts []*Account
	lines    map[string]*line
	watch    map[string]context.CancelFunc
	state    map[string]State
	subs     map[chan Event]bool
	tokens   map[string]token
	signins  map[string]*signin
	outbox   []*Outgoing
	wake     chan struct{}
	life     context.Context
	end      context.CancelFunc
	tokMu    sync.Mutex
	cacheMu  sync.Mutex
	untold   []Head            // arrived while no page was open to hear about it
	told     map[string]uint32 // the newest message already announced, by account
	private  bool              // tests only: lets web fetches reach this computer
}

// State is how an account is doing.
type State struct {
	OK    bool   `json:"ok"`
	Auth  bool   `json:"auth"` // it needs a new password or sign-in
	Error string `json:"error,omitempty"`
}

var errPrivate = errors.New("that address is inside a private network, so it wasn't opened")

func New(st *store.Store) (*Engine, error) {
	e := &Engine{st: st, lines: map[string]*line{}, watch: map[string]context.CancelFunc{}, state: map[string]State{}, subs: map[chan Event]bool{}, told: map[string]uint32{}, tokens: map[string]token{}, signins: map[string]*signin{}, wake: make(chan struct{}, 1)}
	e.life, e.end = context.WithCancel(context.Background())
	d := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, addr string, _ syscall.RawConn) error {
		h, _, _ := net.SplitHostPort(addr)
		h, _, _ = strings.Cut(h, "%")
		if ip := net.ParseIP(h); !e.private && (ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast()) {
			return errPrivate
		}
		return nil
	}}
	e.web = &http.Client{Timeout: 25 * time.Second, Transport: &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 10 * time.Second, ForceAttemptHTTP2: true, MaxIdleConns: 10, IdleConnTimeout: 30 * time.Second}}
	if err := st.Get("accounts", &e.accounts); err != nil && !errors.Is(err, store.ErrNone) {
		return nil, err
	}
	if err := st.Get("outbox", &e.outbox); err != nil && !errors.Is(err, store.ErrNone) {
		return nil, err
	}
	for _, o := range e.outbox {
		if o.State == "sending" { // closed half-way through: never risk sending twice
			o.State, o.Error = "failed", smtp.ErrMaybe.Error()
		}
	}
	return e, nil
}

// Start begins watching every inbox and sending what's waiting.
func (e *Engine) Start() {
	e.mu.Lock()
	for _, a := range e.accounts {
		e.follow(a)
	}
	e.mu.Unlock()
	go e.sender()
	go e.st.Trim(600 << 20)
}

// StartSending only sends what's waiting, for a command that's over in a moment.
func (e *Engine) StartSending() { go e.sender() }

func (e *Engine) Close() {
	e.end()
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, l := range e.lines {
		l.drop()
	}
}

// Wake reconnects after a phone or laptop has been asleep.
func (e *Engine) Wake() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, a := range e.accounts {
		e.follow(a)
	}
	e.nudge()
}

func (e *Engine) Listen() (chan Event, func()) {
	c := make(chan Event, 64)
	e.mu.Lock()
	e.subs[c] = true
	e.untold = nil // whoever is looking sees it in the list
	e.mu.Unlock()
	return c, func() { e.mu.Lock(); delete(e.subs, c); e.mu.Unlock() }
}

func (e *Engine) tell(kind string, data any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for c := range e.subs {
		select {
		case c <- Event{kind, data}:
		default: // a page that stopped listening doesn't hold up the mail
		}
	}
}

// Tell passes something on to every open page.
func (e *Engine) Tell(kind string, data any) { e.tell(kind, data) }

// Forget drops the mail saved on this device. It comes back from the server when opened.
func (e *Engine) Forget() { e.st.ForgetMail() }

// Drain gives messages that are about to go a moment to leave before the app closes.
func (e *Engine) Drain(most time.Duration) {
	for end := time.Now().Add(most); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		busy := false
		e.mu.Lock()
		for _, o := range e.outbox {
			busy = busy || o.State == "sending" || o.State == "waiting" && o.Tries == 0 && time.Until(o.At) < most
		}
		e.mu.Unlock()
		if !busy {
			return
		}
	}
}

// ---- accounts

func (e *Engine) Accounts() []Account {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := []Account{}
	for _, a := range e.accounts {
		out = append(out, a.Public())
	}
	return out
}

func (e *Engine) States() map[string]State {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[string]State{}
	for k, v := range e.state {
		out[k] = v
	}
	return out
}

func (e *Engine) account(id string) (*Account, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, a := range e.accounts {
		if a.ID == id {
			c := *a
			return &c, nil
		}
	}
	return nil, errors.New("that account isn't here any more")
}

func newID() string { b := make([]byte, 8); rand.Read(b); return hex.EncodeToString(b) }

func valid(s imap.Server) error {
	if s.Host == "" || strings.ContainsAny(s.Host, " /@\r\n") || s.Port < 1 || s.Port > 65535 || s.Security != "tls" && s.Security != "starttls" {
		return errors.New("check the server's name, port and security")
	}
	return nil
}

// Add tries the sign-in, both ways, and only then keeps the account. An account with a known ID is changed instead.
func (e *Engine) Add(a Account) (*Account, error) {
	a.Email, a.Send, a.SendRefresh = strings.TrimSpace(a.Email), "", ""
	if a.ID != "" {
		old, err := e.account(a.ID)
		if err != nil {
			return nil, err
		}
		same := old.IMAP.Host == a.IMAP.Host && old.SMTP.Host == a.SMTP.Host
		if a.Pass == "" && same { // a saved password never goes to a new server by itself
			a.Pass = old.Pass
		}
		if a.Refresh == "" && same {
			a.Refresh, a.Client, a.Secret = old.Refresh, old.Client, old.Secret
		}
		if a.Sign == "microsoft" && old.Send == "graph" && a.Client == old.Client && strings.EqualFold(a.Email, old.Email) {
			a.Send, a.SendRefresh = old.Send, old.SendRefresh
		}
		if a.Others == nil {
			a.Others = old.Others
		}
	}
	if _, browser := services[a.Sign]; !browser {
		a.Refresh, a.Client, a.Secret = "", "", ""
	}
	if a.Sign == "web" {
		if !strings.HasPrefix(a.Web, "https://") {
			return nil, errors.New("the address of the webmail should start with https://")
		}
	} else {
		if err := mime.Check(a.Email); err != nil {
			return nil, err
		}
		if a.User == "" {
			a.User = a.Email
		}
		if err := errors.Join(valid(a.IMAP), valid(a.SMTP)); err != nil {
			return nil, errors.New("check the server's name, port and security")
		}
		if a.Sign == "app" { // they're shown in groups of four, but the spaces aren't part of them
			a.Pass = strings.ReplaceAll(a.Pass, " ", "")
		}
		if err := e.try(&a); err != nil {
			return nil, err
		}
	}
	e.mu.Lock()
	if a.ID == "" {
		for _, x := range e.accounts {
			if strings.EqualFold(x.Email, a.Email) && a.Email != "" {
				e.mu.Unlock()
				return nil, errors.New("that address is already here")
			}
		}
		a.ID = newID()
		e.accounts = append(e.accounts, &a)
	} else {
		for i, x := range e.accounts {
			if x.ID == a.ID {
				e.accounts[i] = &a
			}
		}
	}
	err := e.st.Put("accounts", e.accounts)
	if l := e.lines[a.ID]; l != nil {
		l.drop()
		delete(e.lines, a.ID)
	}
	delete(e.tokens, a.ID)
	e.follow(&a)
	e.mu.Unlock()
	p := a.Public()
	return &p, err
}

// Edit changes the parts that don't need a new sign-in.
func (e *Engine) Edit(id, name, signature, color string, others []mime.Address) error {
	if len(others) > 100 {
		return errors.New("that's too many addresses")
	}
	for _, o := range others {
		if err := mime.Check(o.Email); err != nil {
			return err
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, a := range e.accounts {
		if a.ID == id {
			a.Name, a.Signature, a.Color, a.Others = name, signature, color, others
		}
	}
	return e.st.Put("accounts", e.accounts)
}

// sender gives the address a message goes from: the account's own, or another one that belongs to it.
func (a *Account) sender(want mime.Address) mime.Address {
	for _, o := range a.Others {
		if strings.EqualFold(o.Email, want.Email) {
			if o.Name == "" {
				o.Name = a.Name
			}
			return o
		}
	}
	return mime.Address{Name: a.Name, Email: a.Email}
}

// try signs in to both servers.
func (e *Engine) try(a *Account) error {
	c, err := e.dial(e.life, a)
	if err != nil {
		return friendly(err, a.IMAP.Host, "incoming")
	}
	c.Close()
	if a.Send == "graph" {
		return nil
	}
	w, err := e.who(a)
	if err != nil {
		return err
	}
	err = smtp.Test(a.SMTP, w, func(pin string) { a.SMTP.Pin = pin })
	if switchedOff(a, err) { // reading works, and the page then offers the other way to send
		a.Send = "off"
		return nil
	}
	return friendly(err, a.SMTP.Host, "outgoing")
}

func busy(host string, wait time.Duration) error {
	in := "a moment"
	if wait > 50*time.Second {
		if in = "a minute"; wait > 90*time.Second {
			in = fmt.Sprintf("%d minutes", int((wait+30*time.Second)/time.Minute))
		}
	}
	return fmt.Errorf("%s is busy and asked for a break. Try again in %s", host, in)
}

func friendly(err error, host, which string) error {
	var d *net.DNSError
	var n net.Error
	var said *imap.Error
	if errors.As(err, &said) {
		if wait, ok := said.Pause(); ok {
			return busy(host, wait)
		}
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, imap.ErrAuth):
		return fmt.Errorf("%w. The %s server said: %s", imap.ErrAuth, which, strings.TrimPrefix(err.Error(), imap.ErrAuth.Error()+": "))
	case errors.As(err, &d):
		return fmt.Errorf("there's no %s server called %s, or you're offline", which, host)
	case errors.Is(err, syscall.ECONNREFUSED) && (host == "127.0.0.1" || host == "localhost"):
		return errors.New("Proton Mail Bridge isn't running on this computer. Start it and try again")
	case errors.As(err, &n) && n.Timeout():
		return fmt.Errorf("%s didn't answer", host)
	}
	return fmt.Errorf("%s (%s server %s)", err.Error(), which, host)
}

func (e *Engine) Remove(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if stop := e.watch[id]; stop != nil {
		stop()
		delete(e.watch, id)
	}
	if l := e.lines[id]; l != nil {
		l.drop()
		delete(e.lines, id)
	}
	delete(e.state, id)
	delete(e.tokens, id)
	delete(e.tokens, "send:"+id)
	keep := []*Account{}
	for _, a := range e.accounts {
		if a.ID != id {
			keep = append(keep, a)
		}
	}
	e.accounts = keep
	var wait []*Outgoing
	for _, o := range e.outbox {
		if o.Account != id {
			wait = append(wait, o)
		}
	}
	e.outbox = wait
	e.st.Put("outbox", e.outbox)
	var fs []imap.Folder
	if e.st.Get("folders/"+id, &fs) == nil {
		for _, f := range fs {
			e.st.Remove("heads/" + id + "/" + f.Name)
		}
	}
	e.st.Remove("folders/" + id)
	e.st.ForgetMail() // names are scrambled, so one account's saved mail can't be picked out: the rest comes back when opened
	return e.st.Put("accounts", e.accounts)
}

// ---- connections

func (e *Engine) who(a *Account) (smtp.Who, error) {
	if _, browser := services[a.Sign]; browser {
		t, err := e.token(a)
		return smtp.Who{User: a.User, Token: t}, err
	}
	return smtp.Who{User: a.User, Pass: a.Pass}, nil
}

func (e *Engine) dial(ctx context.Context, a *Account) (*imap.Client, error) {
	w, err := e.who(a)
	if err != nil {
		return nil, err
	}
	c, err := imap.Dial(ctx, a.IMAP, func(pin string) { a.IMAP.Pin = pin })
	if err != nil {
		return nil, err
	}
	if w.Token != "" {
		err = c.Token(w.User, w.Token)
	} else {
		err = c.Login(w.User, w.Pass)
	}
	if err != nil {
		c.Drop()
		return nil, err
	}
	for _, h := range []string{"163.com", "126.com"} { // NetEase turns away apps that don't say what they are
		if within(a.IMAP.Host, h) {
			c.Do(`ID ("name" "Thistle Mail" "vendor" "RBIndustries")`)
		}
	}
	return c, nil
}

// line is an account's working connection. One thing happens on it at a time.
type line struct {
	mu   sync.Mutex
	c    *imap.Client
	cmu  sync.Mutex
	used time.Time
	rest time.Time // the server asked to be left alone until then
}

func (l *line) set(c *imap.Client) { l.cmu.Lock(); l.c = c; l.cmu.Unlock() }
func (l *line) drop() {
	l.cmu.Lock()
	defer l.cmu.Unlock()
	if l.c != nil {
		l.c.Drop()
	}
}

// with runs f on the account's connection, with a folder open if one is named. If a connection that had been lying
// idle turns out to be dead, it's made again and f runs once more; f must be safe to repeat, or say so with once.
func (e *Engine) with(id, folder string, once bool, f func(*imap.Client) error) error {
	a, err := e.account(id)
	if err != nil {
		return err
	}
	if a.Sign == "web" {
		return errors.New("this one opens on its own site")
	}
	e.mu.Lock()
	l := e.lines[id]
	if l == nil {
		l = &line{}
		e.lines[id] = l
	}
	e.mu.Unlock()
	l.mu.Lock()
	defer l.mu.Unlock()
	if wait := time.Until(l.rest); wait > 0 { // asking sooner only makes the wait longer
		return busy(a.IMAP.Host, wait)
	}
	pause := func(err error) bool {
		var said *imap.Error
		if errors.As(err, &said) {
			if wait, ok := said.Pause(); ok {
				l.rest = time.Now().Add(wait)
				return true
			}
		}
		return false
	}
	for try := 0; ; try++ {
		if l.c != nil && time.Since(l.used) > 90*time.Second { // ask before trusting it
			if _, err := l.c.Do("NOOP"); err != nil {
				l.c.Drop()
				l.set(nil)
			}
		}
		if l.c == nil {
			c, err := e.dial(e.life, a)
			if err != nil {
				pause(err)
				e.report(id, friendly(err, a.IMAP.Host, "incoming"))
				return friendly(err, a.IMAP.Host, "incoming")
			}
			l.set(c)
		}
		ran := false
		err := func() error {
			if folder != "" && l.c.Selected != folder {
				if err := l.c.Select(folder); err != nil {
					return err
				}
			}
			ran = true
			return f(l.c)
		}()
		l.used = time.Now()
		if pause(err) {
			return friendly(err, a.IMAP.Host, "incoming")
		}
		var said *imap.Error
		if err == nil || errors.As(err, &said) && said.Status != "BYE" {
			return err
		}
		l.c.Drop()
		l.set(nil)
		if try > 0 || once && ran || e.life.Err() != nil {
			return friendly(err, a.IMAP.Host, "incoming")
		}
	}
}

func (e *Engine) report(id string, err error) {
	s := State{OK: err == nil}
	if err != nil {
		s.Error, s.Auth = err.Error(), errors.Is(err, imap.ErrAuth)
	}
	e.mu.Lock()
	same := e.state[id] == s
	e.state[id] = s
	e.mu.Unlock()
	if !same {
		e.tell("state", map[string]any{"account": id, "state": s})
	}
}

// follow watches one inbox. Called with e.mu held.
func (e *Engine) follow(a *Account) {
	if stop := e.watch[a.ID]; stop != nil {
		stop()
	}
	if a.Sign == "web" {
		return
	}
	ctx, stop := context.WithCancel(e.life)
	e.watch[a.ID] = stop
	go e.watcher(ctx, a.ID)
}

func (e *Engine) watcher(ctx context.Context, id string) {
	wait := 5 * time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := e.watchOnce(ctx, id)
		if ctx.Err() != nil {
			return
		}
		if a, no := e.account(id); no == nil {
			e.report(id, friendly(err, a.IMAP.Host, "incoming"))
		}
		if time.Since(started) > 5*time.Minute {
			wait = 5 * time.Second
		}
		if errors.Is(err, imap.ErrAuth) { // asking again and again with a wrong password gets accounts locked
			return
		}
		now := wait
		var said *imap.Error
		if errors.As(err, &said) {
			if p, ok := said.Pause(); ok {
				now = p
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(now):
		}
		wait = old.Min(wait*2, 5*time.Minute)
	}
}

func (e *Engine) watchOnce(ctx context.Context, id string) error {
	a, err := e.account(id)
	if err != nil {
		return err
	}
	c, err := e.dial(ctx, a)
	if err != nil {
		return err
	}
	defer c.Drop()
	stop := old.After(ctx, c.Drop)
	defer stop()
	if err := c.Select("INBOX"); err != nil {
		return err
	}
	for {
		had := c.Box.Exists
		fresh, err := e.arrivals(c, id)
		if err != nil {
			return err
		}
		e.report(id, nil)
		e.mu.Lock()
		if len(e.subs) == 0 {
			e.untold = append(e.untold, fresh...)
		}
		e.mu.Unlock()
		e.tell("mail", map[string]any{"account": id, "folder": "INBOX", "new": fresh})
		if c.Box.Exists != had { // more came in while we were looking
			continue
		}
		if c.Has("IDLE") {
			for changed := false; !changed; {
				if changed, err = c.Idle(ctx, 9*time.Minute); err != nil {
					return err
				}
			}
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Minute):
		}
		if _, err := c.Do("NOOP"); err != nil {
			return err
		}
	}
}

// arrivals brings the inbox up to date and gives back what's new. The watcher and a background check can both be
// looking at the same moment; only the first gets each message.
func (e *Engine) arrivals(c *imap.Client, id string) ([]Head, error) {
	got, err := e.refresh(c, id, "INBOX", 60)
	if err != nil {
		return nil, err
	}
	k := fmt.Sprintf("%s/%d", id, c.Box.UIDValidity)
	e.mu.Lock()
	defer e.mu.Unlock()
	was, out := e.told[k], []Head{}
	for _, h := range got {
		if h.UID > was {
			out = append(out, h)
			e.told[k] = old.Max(e.told[k], h.UID)
		}
	}
	return out, nil
}

// Check looks once at every inbox, for a phone that wakes the app in the background.
func (e *Engine) Check() []Head {
	out := []Head{}
	for _, a := range e.Accounts() {
		if a.Sign == "web" {
			continue
		}
		var got []Head
		if e.with(a.ID, "INBOX", false, func(c *imap.Client) (err error) {
			if err = c.Select("INBOX"); err == nil {
				got, err = e.arrivals(c, a.ID)
			}
			return
		}) == nil {
			out = append(out, got...)
		}
	}
	// the watcher may have got to some of it first
	e.mu.Lock()
	out = append(out, e.untold...)
	e.untold = nil
	e.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Date.After(out[j].Date) })
	return out
}

// ---- things the page keeps

func (e *Engine) Load(key string) (json.RawMessage, error) {
	b, err := e.st.Read("page/" + key)
	if errors.Is(err, store.ErrNone) {
		return json.RawMessage("null"), nil
	}
	return b, err
}

func (e *Engine) Save(key string, v json.RawMessage) error {
	if len(v) == 0 || string(v) == "null" {
		e.st.Remove("page/" + key)
		return nil
	}
	return e.st.Write("page/"+key, v)
}
