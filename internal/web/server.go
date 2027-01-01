// Package web serves the app's page and its few commands to this device only.
package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	stdmime "mime"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/engine"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
	"github.com/Edx-X11/Thistle-Mail/internal/update"
	pages "github.com/Edx-X11/Thistle-Mail/web"
)

type Info struct {
	Version  string          `json:"version"`
	Platform string          `json:"platform"` // windows, darwin, linux, freebsd, android or ios
	Key      string          `json:"key"`      // where the storage key is kept
	SignIn   map[string]bool `json:"signIn"`   // which browser sign-ins this build can do by itself
	Thistle  bool            `json:"thistle"`  // the browser is installed here
}

type Server struct {
	E     *engine.Engine
	Info  Info
	Token string
	Open  func(string) error // opens a link outside the app; nil where the window does that itself
	Show  func()             // brings the window forward
	Quit  func()             // closes the app
	Up    *update.Updater

	mu     sync.Mutex
	l      net.Listener
	srv    *http.Server
	host   string
	opened int
	left   time.Time
	mailto string
}

func New(e *engine.Engine, info Info) *Server {
	b := make([]byte, 24)
	rand.Read(b)
	if info.Platform == "" {
		info.Platform = runtime.GOOS
	}
	info.SignIn = engine.Built()
	return &Server{E: e, Info: info, Token: hex.EncodeToString(b), left: time.Now()}
}

// Start listens on this device only. addr is "127.0.0.1:0" for any free port.
func (s *Server) Start(addr string) error {
	l, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.l, s.host = l, l.Addr().String()
	s.srv = &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go s.srv.Serve(l)
	return nil
}

func (s *Server) Address() string { s.mu.Lock(); defer s.mu.Unlock(); return s.host }
func (s *Server) URL() string     { return "http://" + s.Address() + "/?k=" + s.Token }

// Wake checks that the page can still reach us, and listens again if the phone took the port away in its sleep.
func (s *Server) Wake() string {
	a := s.Address()
	if c, err := net.DialTimeout("tcp", a, time.Second); err == nil {
		c.Close()
	} else {
		s.mu.Lock()
		s.srv.Close()
		s.mu.Unlock()
		if s.Start(a) != nil {
			s.Start("127.0.0.1:0")
		}
	}
	s.E.Wake()
	return s.URL()
}

// Alone tells how long no page has been open.
func (s *Server) Alone() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.opened > 0 {
		return 0
	}
	return time.Since(s.left)
}

const policy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https: http:; font-src 'self'; media-src 'self' data: blob:; connect-src 'self' wss: https://edx-x11.github.io https://api.open-meteo.com https://geocoding-api.open-meteo.com; frame-src 'self'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"

func (s *Server) cookie() string {
	_, port, _ := strings.Cut(s.Address(), ":")
	return "thistle_mail_" + port
}

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", policy)
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
	if r.Host != s.Address() { // a website whose name was pointed at this computer
		http.Error(w, "This is Thistle Mail, and it only answers to itself.", http.StatusForbidden)
		return
	}
	if k := r.URL.Query().Get("k"); r.URL.Path == "/" && k != "" {
		if !same(k, s.Token) {
			http.Error(w, "That link has expired. Open Thistle Mail again.", http.StatusForbidden)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: s.cookie(), Value: s.Token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if r.URL.Path == "/signed-in" && r.Method == "GET" { // a provider's page sending someone back. It proves itself with its state
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		title, text := "You're signed in", "Go back to Thistle Mail. You can close this page."
		if !s.E.BrowserBack(r.URL.Query()) {
			title, text = "That didn't work", "Go back to Thistle Mail and try again. You can close this page."
		} else if s.Show != nil {
			s.Show()
		}
		fmt.Fprintf(w, `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Thistle Mail</title><body style="margin:0;min-height:100vh;display:grid;place-content:center;text-align:center;background:#160c12;color:#f1dfe3;font:17px/1.6 system-ui,sans-serif"><h1 style="margin:0;color:#fff4f6">%s</h1><p>%s</p></body></html>`, title, text)
		return
	}
	pass := ""
	if c, err := r.Cookie(s.cookie()); err == nil {
		pass = c.Value
	}
	if a := r.Header.Get("Authorization"); strings.HasPrefix(a, "Bearer ") {
		pass = a[7:]
	}
	if !same(pass, s.Token) {
		http.Error(w, "Open Thistle Mail from its icon.", http.StatusForbidden)
		return
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		http.Error(w, "Other sites can't use this.", http.StatusForbidden)
		return
	}
	switch {
	case r.URL.Path == "/api/events":
		s.events(w, r)
	case r.URL.Path == "/api/file" && r.Method == "GET":
		s.file(w, r)
	case r.URL.Path == "/api/export" && r.Method == "GET":
		s.export(w, r)
	case r.URL.Path == "/api/import" && r.Method == "POST" && r.Header.Get("X-Thistle") != "": // another site can't send that header
		q := r.URL.Query()
		b, err := s.E.Import(r.Context(), q.Get("account"), q.Get("folder"), r.Body, func(b engine.Brought) { s.E.Tell("import", b) })
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"error": sentence(err.Error()), "done": b})
			return
		}
		json.NewEncoder(w).Encode(b)
	case r.URL.Path == "/seed.js":
		s.seed(w)
	case strings.HasPrefix(r.URL.Path, "/api/"):
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" { // a plain form can't send this
			http.Error(w, "No.", http.StatusMethodNotAllowed)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 50<<20)
		v, err := s.Do(r.Context(), strings.TrimPrefix(r.URL.Path, "/api/"), r.Body)
		h.Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusUnprocessableEntity)
			v = map[string]string{"error": sentence(err.Error())}
		}
		json.NewEncoder(w).Encode(v)
	case r.URL.Path == "/thistle/patch/patch.html":
		// Thistle's own chat page, unchanged but for the line that brings back what it saved
		b, _ := fs.ReadFile(static, "thistle/patch/patch.html")
		h.Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, strings.Replace(string(b), "<script", `<script src="/seed.js"></script><script`, 1))
	case r.URL.Path == "/thistle/mood/mood.html": // Thistle's Moods page, with its questions passed to the window around it
		b, _ := fs.ReadFile(static, "thistle/mood/mood.html")
		h.Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, strings.Replace(string(b), "<script", `<script src="/moodpage.js"></script><script`, 1))
	case r.Method == "GET":
		http.FileServer(http.FS(static)).ServeHTTP(w, r)
	default:
		http.Error(w, "No.", http.StatusMethodNotAllowed)
	}
}

var static fs.FS = pages.Files

func sentence(s string) string {
	if s == "" {
		return "Something went wrong."
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.ContainsAny(s[len(s)-1:], ".!?") {
		s += "."
	}
	return s
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		return
	}
	c, stop := s.E.Listen()
	defer stop()
	s.mu.Lock()
	s.opened++
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.opened--; s.left = time.Now(); s.mu.Unlock() }()
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, "retry: 1500\n\n")
	f.Flush()
	beat := time.NewTicker(20 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-beat.C:
			fmt.Fprint(w, ": still here\n\n")
		case e := <-c:
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
		f.Flush()
	}
}

// seed gives the Patch chat what it saved last time. It keeps things in localStorage, which is a new one at each start.
func (s *Server) seed(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/javascript")
	v, err := s.E.Load("patch")
	if err != nil || string(v) == "null" {
		v = json.RawMessage("{}")
	}
	fmt.Fprintf(w, "(()=>{const s=%s;for(const k in s)if(localStorage.getItem(k)===null)localStorage.setItem(k,s[k]);const put=Storage.prototype.setItem;Storage.prototype.setItem=function(k,v){put.call(this,k,v);if(this===localStorage&&/^patch\\.|^weather/.test(k)){const o={};for(let i=0;i<localStorage.length;i++){const n=localStorage.key(i);if(/^patch\\.|^weather/.test(n))o[n]=localStorage.getItem(n);}fetch('/api/save',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({key:'patch',value:o})}).catch(()=>{});}};})();", v)
}

// export sends a whole folder as an mbox file, as it comes from the provider.
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	begun := false
	_, err := s.E.Export(r.Context(), q.Get("account"), q.Get("folder"), w, func() {
		begun = true
		h := w.Header()
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", stdmime.FormatMediaType("attachment", map[string]string{"filename": q.Get("name") + ".mbox"}))
	})
	if err == nil {
		return
	}
	if !begun {
		http.Error(w, sentence(err.Error()), http.StatusBadGateway)
		return
	}
	panic(http.ErrAbortHandler) // half a mailbox must not look like a whole one
}

var viewable = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	uid, _ := strconv.ParseUint(q.Get("uid"), 10, 32)
	var inside []int
	for _, x := range strings.Split(q.Get("inside"), ",") {
		if i, err := strconv.Atoi(x); err == nil {
			inside = append(inside, i)
		}
	}
	var b []byte
	var name, kind string
	if q.Get("raw") != "" {
		x, err := s.E.Raw(q.Get("account"), q.Get("folder"), uint32(uid), inside...)
		if err != nil {
			http.Error(w, sentence(err.Error()), http.StatusNotFound)
			return
		}
		b, name, kind = x, "message.eml", "message/rfc822"
	} else {
		i, err := strconv.Atoi(q.Get("i"))
		if err != nil {
			i = -1
		}
		p, err := s.E.Part(q.Get("account"), q.Get("folder"), uint32(uid), i, inside...)
		if err != nil {
			http.Error(w, sentence(err.Error()), http.StatusNotFound)
			return
		}
		b, name, kind = p.Data(), p.Name, p.Type
	}
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if q.Get("show") != "" && viewable[kind] {
		h.Set("Content-Type", kind)
	} else {
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", stdmime.FormatMediaType("attachment", map[string]string{"filename": name}))
	}
	h.Set("Content-Length", strconv.Itoa(len(b)))
	w.Write(b)
}

// Mailto hands a mailto: link to the page, now or when it opens.
func (s *Server) Mailto(u string) {
	s.mu.Lock()
	s.mailto = u
	s.mu.Unlock()
	s.E.Tell("mailto", nil)
	if s.Show != nil {
		s.Show()
	}
}

type request struct {
	Account  string           `json:"account"`
	Folder   string           `json:"folder"`
	Folders  []string         `json:"folders"`
	UID      uint32           `json:"uid"`
	UIDs     []uint32         `json:"uids"`
	Inside   []int            `json:"inside"`
	N        uint32           `json:"n"`
	Saved    bool             `json:"saved"`
	Fresh    bool             `json:"fresh"`
	Text     string           `json:"text"`
	What     string           `json:"what"`
	On       bool             `json:"on"`
	To       string           `json:"to"`
	Role     string           `json:"role"`
	ID       string           `json:"id"`
	Email    string           `json:"email"`
	Client   string           `json:"client"`
	Secret   string           `json:"secret"`
	Code     string           `json:"code"`
	Name     string           `json:"name"`
	Sign     string           `json:"signature"`
	Color    string           `json:"color"`
	Others   []mime.Address   `json:"others"`
	Key      string           `json:"key"`
	Value    json.RawMessage  `json:"value"`
	URL      string           `json:"url"`
	New      *engine.Account  `json:"new"`
	Outgoing *engine.Outgoing `json:"outgoing"`
	Draft    *mime.Draft      `json:"draft"`
	Old      *engine.Place    `json:"old"`
}

// Do runs one of the app's commands. The page, the terminal and the tests all come through here.
func (s *Server) Do(ctx context.Context, name string, body io.Reader) (any, error) {
	var q request
	if err := json.NewDecoder(body).Decode(&q); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			return nil, errors.New("that's too big to send")
		}
		return nil, errors.New("that request didn't make sense")
	}
	e, ok := s.E, map[string]bool{"ok": true}
	switch name {
	case "start":
		s.mu.Lock()
		m := s.mailto
		s.mailto = ""
		s.mu.Unlock()
		return map[string]any{"info": s.Info, "providers": engine.Providers, "accounts": e.Accounts(), "states": e.States(), "mailto": m}, nil
	case "find":
		p, sure, err := e.Find(ctx, q.Email)
		return map[string]any{"provider": p, "sure": sure}, err
	case "add":
		if q.New == nil {
			return nil, errors.New("nothing to add")
		}
		return e.Add(*q.New)
	case "edit":
		return ok, e.Edit(q.Account, q.Name, q.Sign, q.Color, q.Others)
	case "remove":
		return ok, e.Remove(q.Account)
	case "microsoft":
		return e.MicrosoftStart(q.Client)
	case "microsoft-finish":
		if q.New == nil {
			return nil, errors.New("nothing to add")
		}
		a, err := e.MicrosoftFinish(q.ID, *q.New)
		return map[string]any{"account": a}, err
	case "bridge":
		return findBridge(), nil
	case "bridge-open":
		return ok, openBridge()
	case "update": // is there a newer one?
		if s.Up == nil {
			return nil, errors.New("this copy can't look for updates")
		}
		return s.Up.Look(context.Background())
	case "update-get": // takes a while, so the answer comes as an event
		if s.Up == nil {
			return nil, errors.New("this copy can't update itself")
		}
		go func() {
			st, err := s.Up.Get(context.Background(), q.Text)
			out := map[string]any{"state": st}
			if err != nil {
				out["error"] = err.Error()
			}
			e.Tell("update", out)
		}()
		return ok, nil
	case "restart":
		if s.Up == nil || s.Quit == nil {
			return nil, errors.New("close the app and open it again")
		}
		s.Up.Again()
		time.AfterFunc(300*time.Millisecond, s.Quit) // after this answer
		return ok, nil
	case "sending":
		return e.SendingStart(q.Account)
	case "sending-finish":
		done, err := e.SendingFinish(q.ID)
		return map[string]bool{"done": done}, err
	case "browser":
		at := s.Address()
		if at == "" { // from a terminal: nobody is listening, so the address gets pasted in
			at = "127.0.0.1:1"
		}
		return e.BrowserStart(q.Account, q.What, q.Client, q.Secret, q.Email, "http://"+at+"/signed-in")
	case "browser-finish":
		if q.New == nil {
			return nil, errors.New("nothing to add")
		}
		a, err := e.BrowserFinish(q.ID, q.Code, *q.New)
		return map[string]any{"account": a}, err
	case "folders":
		return e.Folders(q.Account, q.Fresh)
	case "create":
		return ok, e.Create(q.Account, q.Name)
	case "read-all":
		n, err := e.ReadAll(q.Account, q.Folder)
		return map[string]int{"n": n}, err
	case "empty":
		n, err := e.Empty(q.Account, q.Folder)
		return map[string]int{"n": n}, err
	case "rename":
		to, err := e.Rename(q.Account, q.Folder, q.Name)
		return map[string]string{"to": to}, err
	case "remove-folder":
		n, err := e.RemoveFolder(q.Account, q.Folder)
		return map[string]int{"n": n}, err
	case "unread":
		return e.Unread(q.Account, q.Folders)
	case "list":
		return e.List(q.Account, q.Folder, q.N, q.Saved)
	case "senders":
		l, more, err := e.Senders(q.Account, q.Folder)
		return map[string]any{"senders": l, "more": more}, err
	case "replied":
		at, err := time.Parse(time.RFC3339, q.What)
		if err != nil {
			return nil, err
		}
		h, err := e.Replied(q.Account, q.ID, q.Folders, q.Text, at)
		return map[string]any{"reply": h}, err
	case "search":
		return e.Search(q.Account, q.Folder, q.Text)
	case "ready":
		n, err := e.Ready(ctx, q.Account, q.Folder, int(q.N))
		return map[string]int{"n": n}, err
	case "message":
		return e.Message(q.Account, q.Folder, q.UID, q.Inside...)
	case "pages": // how many pages are open, for tests
		s.mu.Lock()
		defer s.mu.Unlock()
		return map[string]int{"open": s.opened}, nil
	case "part":
		p, err := e.Part(q.Account, q.Folder, q.UID, int(q.N))
		if err != nil {
			return nil, err
		}
		return map[string]any{"data": p.Data()}, nil
	case "accounts":
		return e.Accounts(), nil
	case "mark":
		return ok, e.Mark(q.Account, q.Folder, q.UIDs, q.What, q.On)
	case "move":
		to, err := e.Move(q.Account, q.Folder, q.UIDs, q.To, q.Role)
		return map[string]string{"to": to}, err
	case "delete":
		good, err := e.Delete(q.Account, q.Folder, q.UIDs)
		return map[string]bool{"forGood": good}, err
	case "send":
		if q.Outgoing == nil {
			return nil, errors.New("nothing to send")
		}
		o, err := e.Send(*q.Outgoing)
		if err != nil {
			return nil, err
		}
		return map[string]string{"id": o.ID, "message": o.Draft.ID}, nil
	case "outbox":
		return e.Outbox(), nil
	case "cancel":
		return e.Cancel(q.ID)
	case "retry":
		return ok, e.Retry(q.ID)
	case "draft":
		if q.Draft == nil {
			return nil, errors.New("nothing to save")
		}
		return e.SaveDraft(q.Account, *q.Draft, q.Old)
	case "unsubscribe":
		return ok, e.Unsubscribe(q.Account, q.Folder, q.UID)
	case "fetch":
		b, kind, final, err := e.Fetch(ctx, q.URL)
		if err != nil {
			return nil, err
		}
		_, p, _ := stdmime.ParseMediaType(kind)
		return map[string]any{"body": b, "charset": p["charset"], "url": final}, nil
	case "load":
		return e.Load(q.Key)
	case "save":
		return ok, e.Save(q.Key, q.Value)
	case "forget":
		e.Forget()
		return ok, nil
	case "wake":
		e.Wake()
		return ok, nil
	case "mailto":
		s.Mailto(q.URL)
		return ok, nil
	case "show":
		if s.Show != nil {
			s.Show()
		}
		return map[string]any{"url": s.URL(), "window": s.Show != nil}, nil
	case "open":
		u, err := url.Parse(q.URL)
		if err != nil || u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "tel" {
			return nil, errors.New("that link can't be opened")
		}
		if s.Open == nil {
			return map[string]bool{"ok": false}, nil
		}
		return ok, s.Open(q.URL)
	}
	return nil, errors.New("there's no such command")
}
