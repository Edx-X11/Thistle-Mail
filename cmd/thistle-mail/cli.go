package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/engine"
	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
)

// term is one use of the terminal: which account, and how to reach the mail (our own, or the open app's).
type term struct {
	web   func(method, path string, body io.Reader) (*http.Response, error) // the app's own address, for whole files
	call  func(cmd string, q, out any) error
	want  string // an account's address, or ""
	json  bool
	in    *bufio.Reader
	shell bool
	ended bool // nothing more will be typed
	last  int  // the number read last, so Enter goes on to the next
}

type row struct {
	Account, Folder string
	UID             uint32
}

type req map[string]any

var terminal map[string]func(*term, []string) error

func init() {
	flag := func(what string, on bool) func(*term, []string) error {
		return func(t *term, a []string) error { return t.each(a, "mark", req{"what": what, "on": on}) }
	}
	move := func(role string) func(*term, []string) error {
		return func(t *term, a []string) error { return t.each(a, "move", req{"role": role}) }
	}
	terminal = map[string]func(*term, []string) error{
		"accounts": (*term).accounts, "add": (*term).add, "folders": (*term).folders, "list": (*term).list, "read": (*term).read, "save": (*term).save,
		"export": (*term).export, "import": (*term).bring, "search": (*term).search, "send": (*term).send, "sending": (*term).sending, "reply": (*term).reply, "unread": (*term).unread, "watch": (*term).watch,
		"delete": func(t *term, a []string) error { return t.each(a, "delete", req{}) }, "archive": move("archive"), "junk": move("junk"),
		"star": flag("starred", true), "unstar": flag("starred", false), "seen": flag("seen", true), "unseen": flag("seen", false),
	}
}

func inTerminal(dir string, words []string) error {
	t := &term{in: bufio.NewReader(os.Stdin)}
	var rest []string
	for i := 0; i < len(words); i++ {
		if len(rest) == 0 || !(rest[0] == "send" || rest[0] == "reply") || words[i] == "--json" {
			if words[i] == "-A" && i+1 < len(words) {
				i++
				t.want = words[i]
				continue
			} else if words[i] == "--json" {
				t.json = true
				continue
			}
		}
		rest = append(rest, words[i])
	}
	t.call = func(c string, q, out any) error { return tell(dir, c, q, out) }
	via := func(at, key string) func(string, string, io.Reader) (*http.Response, error) {
		return func(method, path string, body io.Reader) (*http.Response, error) {
			q, err := http.NewRequest(method, "http://"+at+path, body)
			if err != nil {
				return nil, err
			}
			q.Header.Set("Authorization", "Bearer "+key)
			q.Header.Set("X-Thistle", "1")
			c := http.Client{Transport: &http.Transport{Proxy: nil}}
			return c.Do(q)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "running.json")); err == nil {
		var r running
		if json.Unmarshal(b, &r) == nil && strings.HasPrefix(r.Address, "127.0.0.1:") {
			t.web = via(r.Address, r.Token)
		}
	}
	var x any
	if err := t.call("accounts", req{}, &x); err == errNone {
		s, done, err := start(dir)
		if err != nil {
			return err
		}
		defer func() {
			if s.Alone() == 0 {
				fmt.Fprintln(os.Stderr, "Your mail is open in a window too. This ends when you close it.")
				for s.Alone() < 3*time.Second {
					time.Sleep(time.Second)
				}
			}
			done()
		}()
		s.E.StartSending()
		t.web = via(s.Address(), s.Token)
		t.call = func(c string, q, out any) error {
			b, _ := json.Marshal(q)
			v, err := s.Do(context.Background(), c, bytes.NewReader(b))
			if err != nil {
				return err
			}
			if b, err = json.Marshal(v); err != nil {
				return err
			}
			return json.Unmarshal(b, out)
		}
	} else if err != nil {
		return err
	}
	if len(rest) > 0 && rest[0] != "shell" {
		f := terminal[rest[0]]
		if f == nil {
			return fmt.Errorf("%q isn't a command. Try --help", rest[0])
		}
		return f(t, rest[1:])
	}
	return t.prompt()
}

func (t *term) prompt() error {
	t.shell = true
	fmt.Println("Thistle Mail " + version + ". Type help for commands, quit to leave.")
	if err := t.list(nil); err != nil {
		fmt.Println(tame(err.Error()))
	}
	for {
		fmt.Print("mail> ")
		l, err := t.in.ReadString('\n')
		if err != nil && l == "" {
			fmt.Println()
			return nil
		}
		f := strings.Fields(l)
		if len(f) == 0 {
			f = []string{"read", strconv.Itoa(t.last + 1)}
		}
		short := map[string]string{"l": "list", "h": "list", "d": "delete", "a": "archive", "r": "reply", "m": "send", "w": "send", "write": "send", "/": "search", "s": "save", "f": "folders", "n": "read", "u": "unseen"}
		if x := short[f[0]]; x != "" {
			if f[0] == "n" {
				f = []string{"n", strconv.Itoa(t.last + 1)}
			}
			f[0] = x
		}
		if _, err := strconv.Atoi(f[0]); err == nil {
			f = append([]string{"read"}, f...)
		}
		switch f[0] {
		case "q", "quit", "exit", "x":
			return nil
		case "help", "?":
			fmt.Print("  l [folder]  list          3   read number 3      Enter  next one\n  r 3   reply    m to@x.y   write    d 3 delete   a 3 archive   u 3 unread\n  star 3   junk 3   s 3 [where] save attachments   / words  search   f folders\n  accounts   add   unread   quit\n")
			continue
		}
		g := terminal[f[0]]
		if g == nil {
			fmt.Println("That isn't a command. Type help.")
			continue
		}
		if err := g(t, f[1:]); err != nil {
			fmt.Println(tame(err.Error()))
		}
	}
}

// tame takes out anything that could move the cursor, change colours or type into the terminal.
func tame(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r >= 0x7f && r < 0xa0 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return -1
		}
		return r
	}, s)
}
func flat(s string) string { return strings.Join(strings.Fields(tame(s)), " ") }

func fit(s string, n int) string {
	r := []rune(flat(s))
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r) + strings.Repeat(" ", n-len(r))
}

func (t *term) print(v any) error {
	e := json.NewEncoder(os.Stdout)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

func (t *term) mine() ([]engine.Account, error) {
	var all, out []engine.Account
	if err := t.call("accounts", req{}, &all); err != nil {
		return nil, err
	}
	for _, a := range all {
		if a.Sign != "web" && (t.want == "" || strings.EqualFold(a.Email, t.want)) {
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		if t.want != "" {
			return nil, fmt.Errorf("there's no account called %s", t.want)
		}
		return nil, errors.New("there's no account yet. Add one with: thistle-mail add")
	}
	return out, nil
}

func (t *term) accounts([]string) error {
	l, err := t.mine()
	if err != nil {
		return err
	}
	if t.json {
		return t.print(l)
	}
	for _, a := range l {
		fmt.Printf("%s  %s (%s)\n", fit(a.Email, 34), a.IMAP.Host, a.Provider)
	}
	return nil
}

// ask reads one answer. Secrets aren't shown while they're typed.
func (t *term) ask(q string, secret bool) string {
	fmt.Fprint(os.Stderr, q+": ")
	hide := func(how string) bool {
		if runtime.GOOS == "windows" {
			return false
		}
		c := exec.Command("stty", how)
		c.Stdin = os.Stdin
		return c.Run() == nil
	}
	if secret {
		if hide("-echo") {
			defer func() { hide("echo"); fmt.Fprintln(os.Stderr) }()
		} else if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
			fmt.Fprint(os.Stderr, "(it will show as you type) ")
		}
	}
	l, err := t.in.ReadString('\n')
	t.ended = err != nil
	return strings.TrimRight(l, "\r\n")
}

var place = regexp.MustCompile(`^([^\s:]+):(\d+)$`)

func (t *term) add([]string) error {
	mail := strings.TrimSpace(t.ask("Email address", false))
	var f struct {
		Provider engine.Provider
		Sure     bool
	}
	if err := t.call("find", req{"email": mail}, &f); err != nil {
		return err
	}
	p := f.Provider
	fmt.Fprintf(os.Stderr, "%s. %s\n", p.Name, p.Help)
	if p.Link != "" {
		fmt.Fprintln(os.Stderr, p.Link)
	}
	if p.Sign == "web" {
		return errors.New("so it can't be used from a terminal")
	}
	a := engine.Account{Provider: p.ID, Email: mail, Sign: p.Sign, Files: p.Files}
	if p.IMAP != nil {
		a.IMAP, a.SMTP = *p.IMAP, *p.SMTP
	}
	a.Name = t.ask("Your name", false)
	if !f.Sure || p.ID == "other" {
		for _, x := range []struct {
			what string
			s    *imap.Server
		}{{"Incoming (IMAP) server", &a.IMAP}, {"Outgoing (SMTP) server", &a.SMTP}} {
			if v := strings.TrimSpace(t.ask(fmt.Sprintf("%s [%s]", x.what, x.s.Addr()), false)); v != "" {
				m := place.FindStringSubmatch(v)
				if m == nil {
					return errors.New("write it as server:port")
				}
				x.s.Host = m[1]
				x.s.Port, _ = strconv.Atoi(m[2])
				x.s.Security = "tls"
				if m[2] == "587" || m[2] == "143" {
					x.s.Security = "starttls"
				}
			}
		}
		a.User = strings.TrimSpace(t.ask("User name ["+mail+"]", false))
	}
	if p.Sign == "microsoft" {
		return t.microsoft(a)
	}
	if engine.Built()[p.Browser] && !strings.HasPrefix(strings.ToLower(t.ask("Sign in with your browser? [Y/n]", false)), "n") {
		return t.browser(p.Browser, a)
	}
	a.Pass = t.ask("Password", true)
	var got engine.Account
	if err := t.call("add", req{"new": a}, &got); err != nil {
		return err
	}
	fmt.Println(got.Email + " is ready.")
	return nil
}

func (t *term) browser(kind string, a engine.Account) error {
	var s engine.SignIn
	if err := t.call("browser", req{"what": kind, "email": a.Email}, &s); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Open this in a browser and say yes there:\n\n%s\n\n", tame(s.Page))
	q := "Then press Enter. If the browser ended on a page that wouldn't load, paste its address here"
	if s.Type {
		q = "Then type the code it shows you"
	}
	for {
		var r struct{ Account *engine.Account }
		if err := t.call("browser-finish", req{"id": s.ID, "code": t.ask(q, false), "new": a}, &r); err != nil {
			return err
		}
		if r.Account != nil {
			fmt.Println(r.Account.Email + " is ready.")
			return nil
		}
		fmt.Fprintln(os.Stderr, "Nothing has come back yet.")
		if t.ended {
			return errors.New("the sign-in wasn't finished")
		}
	}
}

func (t *term) microsoft(a engine.Account) error {
	client := ""
	if engine.MicrosoftClient == "" {
		fmt.Fprintln(os.Stderr, "This build has no Microsoft client ID of its own. How to make one: https://github.com/Edx-X11/Thistle-Mail/wiki/Signing-In")
		client = strings.TrimSpace(t.ask("Microsoft client ID", false))
	}
	var s engine.SignIn
	if err := t.call("microsoft", req{"client": client}, &s); err != nil {
		return err
	}
	var got *engine.Account
	if err := t.code(s, func() (bool, error) {
		var r struct{ Account *engine.Account }
		err := t.call("microsoft-finish", req{"id": s.ID, "new": a}, &r)
		got = r.Account
		return got != nil, err
	}); err != nil {
		return err
	}
	fmt.Println(got.Email + " is ready.")
	if got.Send == "off" {
		fmt.Fprintln(os.Stderr, "You can read mail now. To send, Microsoft wants one more yes for this mailbox.")
		return t.allow(*got)
	}
	return nil
}

func (t *term) code(s engine.SignIn, done func() (bool, error)) error {
	fmt.Fprintf(os.Stderr, "Open %s and type this code: %s\n", tame(s.Page), tame(s.Code))
	for {
		time.Sleep(time.Duration(s.Every) * time.Second)
		if ok, err := done(); ok || err != nil {
			return err
		}
	}
}

func (t *term) allow(a engine.Account) error {
	var s engine.SignIn
	if err := t.call("sending", req{"account": a.ID}, &s); err != nil {
		return err
	}
	if err := t.code(s, func() (bool, error) {
		var r struct{ Done bool }
		err := t.call("sending-finish", req{"id": s.ID}, &r)
		return r.Done, err
	}); err != nil {
		return err
	}
	fmt.Println(a.Email + " can send now.")
	return nil
}

// sending turns on sending for the Microsoft accounts that can't yet.
func (t *term) sending([]string) error {
	l, err := t.mine()
	if err != nil {
		return err
	}
	for _, a := range l {
		if a.Send == "off" {
			if err := t.allow(a); err != nil {
				return err
			}
			continue
		}
		fmt.Println(a.Email + " can send.")
	}
	return nil
}

func (t *term) folders([]string) error {
	l, err := t.mine()
	if err != nil {
		return err
	}
	for _, a := range l {
		var fs []imap.Folder
		if err := t.call("folders", req{"account": a.ID, "fresh": true}, &fs); err != nil {
			return err
		}
		if t.json {
			if err := t.print(req{"account": a.Email, "folders": fs}); err != nil {
				return err
			}
			continue
		}
		fmt.Println(a.Email)
		for _, f := range fs {
			if f.Open {
				fmt.Println("  " + flat(f.Title))
			}
		}
	}
	return nil
}

func (t *term) folder(id, name string) (string, error) {
	if name == "" || strings.EqualFold(name, "inbox") {
		return "INBOX", nil
	}
	var fs []imap.Folder
	if err := t.call("folders", req{"account": id}, &fs); err != nil {
		return "", err
	}
	for _, f := range fs {
		if strings.EqualFold(f.Title, name) || strings.EqualFold(f.Role, name) || f.Name == name {
			return f.Name, nil
		}
	}
	return "", fmt.Errorf("there's no folder called %s", name)
}

func (t *term) show(l []engine.Head) error {
	rows := []row{}
	for _, h := range l {
		rows = append(rows, row{h.Account, h.Folder, h.UID})
	}
	var ok any
	if err := t.call("save", req{"key": "terminal", "value": rows}, &ok); err != nil {
		return err
	}
	t.last = 0
	if t.json {
		return t.print(l)
	}
	if len(l) == 0 {
		fmt.Println("Nothing here.")
	}
	for i, h := range l {
		mark, who := " ", h.From.Name
		if who == "" {
			who = h.From.Email
		}
		if !h.Seen {
			mark = "*"
		}
		if h.Attached {
			mark += "+"
		} else {
			mark += " "
		}
		day := h.Date.Local().Format("_2 Jan")
		if time.Since(h.Date) < 20*time.Hour {
			day = h.Date.Local().Format(" 15:04")
		}
		fmt.Printf("%3d %s %s %s %s\n", i+1, mark, day, fit(who, 20), strings.TrimRight(fit(h.Subject, 44), " "))
	}
	return nil
}

func (t *term) list(a []string) error {
	as, err := t.mine()
	if err != nil {
		return err
	}
	var all []engine.Head
	for _, x := range as {
		f, err := t.folder(x.ID, strings.Join(a, " "))
		if err != nil {
			if len(as) > 1 {
				continue
			}
			return err
		}
		var l engine.List
		if err := t.call("list", req{"account": x.ID, "folder": f, "n": 60}, &l); err != nil {
			return err
		}
		all = append(all, l.Heads...)
	}
	return t.show(newest(all, 30))
}

func newest(l []engine.Head, n int) []engine.Head {
	for i := 1; i < len(l); i++ {
		for j := i; j > 0 && l[j].Date.After(l[j-1].Date); j-- {
			l[j], l[j-1] = l[j-1], l[j]
		}
	}
	if len(l) > n {
		l = l[:n]
	}
	return l
}

// one is the account to use where only one will do.
func (t *term) one() (*engine.Account, error) {
	as, err := t.mine()
	if err != nil {
		return nil, err
	}
	if len(as) != 1 {
		return nil, errors.New("say which account, with -A me@example.com")
	}
	return &as[0], nil
}

func no(r *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	var x struct{ Error string }
	if json.Unmarshal(b, &x) == nil && x.Error != "" {
		return errors.New(x.Error)
	}
	return errors.New(strings.TrimSpace(string(b)))
}

func (t *term) export(a []string) error {
	if st, err := os.Stdout.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		return errors.New("send it to a file: thistle-mail export archive > archive.mbox")
	}
	x, err := t.one()
	if err != nil {
		return err
	}
	f, err := t.folder(x.ID, strings.Join(a, " "))
	if err != nil {
		return err
	}
	r, err := t.web("GET", "/api/export?"+url.Values{"account": {x.ID}, "folder": {f}, "name": {"mail"}}.Encode(), nil)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return no(r)
	}
	if _, err = io.Copy(os.Stdout, r.Body); err != nil {
		return errors.New("it broke off, so the file isn't whole")
	}
	return nil
}

func (t *term) bring(a []string) error {
	if len(a) == 0 {
		return errors.New("say which file: thistle-mail import old.mbox archive")
	}
	x, err := t.one()
	if err != nil {
		return err
	}
	to, err := t.folder(x.ID, strings.Join(a[1:], " "))
	if err != nil {
		return err
	}
	f, err := os.Open(a[0])
	if err != nil {
		return err
	}
	defer f.Close()
	r, err := t.web("POST", "/api/import?"+url.Values{"account": {x.ID}, "folder": {to}}.Encode(), f)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return no(r)
	}
	var b engine.Brought
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		return err
	}
	fmt.Printf("%d added, %d there already, %d couldn't be used.\n", b.Added, b.Here, b.Refused)
	return nil
}

func (t *term) search(a []string) error {
	if len(a) == 0 {
		return errors.New("say what to look for")
	}
	for i, w := range a { // the shell took the quotes off
		if strings.ContainsAny(w, " \t") && !strings.Contains(w, `"`) {
			if k, v, ok := strings.Cut(w, ":"); ok && !strings.ContainsAny(k, " \t") {
				a[i] = k + `:"` + v + `"`
			} else {
				a[i] = `"` + w + `"`
			}
		}
	}
	as, err := t.mine()
	if err != nil {
		return err
	}
	var all []engine.Head
	for _, x := range as {
		var l []engine.Head
		if err := t.call("search", req{"account": x.ID, "folder": "", "text": strings.Join(a, " ")}, &l); err != nil {
			return err
		}
		all = append(all, l...)
	}
	return t.show(newest(all, 50))
}

func (t *term) pick(n string) (row, error) {
	var l []row
	if err := t.call("load", req{"key": "terminal"}, &l); err != nil {
		return row{}, err
	}
	i, err := strconv.Atoi(n)
	if err != nil || i < 1 || i > len(l) {
		return row{}, fmt.Errorf("there's no number %s in the last list", n)
	}
	return l[i-1], nil
}

func (t *term) message(a []string) (r row, m mime.Message, err error) {
	if len(a) == 0 {
		return r, m, errors.New("say which number")
	}
	if r, err = t.pick(a[0]); err != nil {
		return
	}
	err = t.call("message", req{"account": r.Account, "folder": r.Folder, "uid": r.UID}, &m)
	return
}

func names(l []mime.Address) string {
	var s []string
	for _, a := range l {
		if a.Name != "" {
			s = append(s, a.Name+" <"+a.Email+">")
		} else {
			s = append(s, a.Email)
		}
	}
	return flat(strings.Join(s, ", "))
}

func words(m *mime.Message) string {
	if strings.TrimSpace(m.Text) != "" || m.HTML == "" {
		return strings.ReplaceAll(m.Text, "\r\n", "\n")
	}
	return engine.Plain(m.HTML)
}

func (t *term) read(a []string) error {
	r, m, err := t.message(a)
	if err != nil {
		return err
	}
	t.last, _ = strconv.Atoi(a[0])
	if t.json {
		return t.print(m)
	}
	fmt.Printf("From:    %s\nTo:      %s\nDate:    %s\nSubject: %s\n", names(m.From), names(m.To), m.Date.Local().Format("Mon 2 Jan 2006 15:04"), flat(m.Subject))
	if strings.Contains(strings.ToLower(m.Auth), "dmarc=fail") {
		fmt.Println("Warning: your provider couldn't confirm who sent this.")
	}
	fmt.Println("\n" + strings.TrimSpace(tame(words(&m))) + "\n")
	for _, p := range m.Parts {
		fmt.Printf("[%s, %d kB]\n", flat(p.Name), (p.Size+999)/1000)
	}
	var ok any
	return t.call("mark", req{"account": r.Account, "folder": r.Folder, "uids": []uint32{r.UID}, "what": "seen", "on": true}, &ok)
}

func (t *term) save(a []string) error {
	r, m, err := t.message(a)
	if err != nil {
		return err
	}
	if len(m.Parts) == 0 {
		return errors.New("nothing is attached")
	}
	dir := "."
	if len(a) > 1 {
		dir = a[1]
	}
	for _, p := range m.Parts {
		var f struct{ Data []byte }
		if err := t.call("part", req{"account": r.Account, "folder": r.Folder, "uid": r.UID, "n": p.Index}, &f); err != nil {
			return err
		}
		ext := filepath.Ext(p.Name)
		for i := 1; ; i++ {
			n := p.Name
			if i > 1 {
				n = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(p.Name, ext), i, ext)
			}
			w, err := os.OpenFile(filepath.Join(dir, n), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644) // never over another file
			if errors.Is(err, os.ErrExist) {
				continue
			}
			if err != nil {
				return err
			}
			_, err = w.Write(f.Data)
			if e := w.Close(); err == nil {
				err = e
			}
			if err != nil {
				return err
			}
			fmt.Println(tame(filepath.Join(dir, n)))
			break
		}
	}
	return nil
}

func (t *term) each(a []string, cmd string, q req) error {
	if len(a) == 0 {
		return errors.New("say which number")
	}
	var rs []row
	for _, n := range a {
		r, err := t.pick(n)
		if err != nil {
			return err
		}
		rs = append(rs, r)
	}
	for i, r := range rs {
		x := req{"account": r.Account, "folder": r.Folder, "uids": []uint32{r.UID}}
		for k, v := range q {
			x[k] = v
		}
		var out map[string]any
		if err := t.call(cmd, x, &out); err != nil {
			return err
		}
		switch {
		case out["forGood"] == true:
			fmt.Println(a[i] + " deleted for good.")
		case cmd == "delete":
			fmt.Println(a[i] + " is in the bin.")
		case out["to"] != nil:
			fmt.Println(a[i] + " moved to " + flat(imap.DecodeName(fmt.Sprint(out["to"]))) + ".")
		}
	}
	return nil
}

func (t *term) body() (string, error) {
	st, err := os.Stdin.Stat()
	if t.shell || err == nil && st.Mode()&os.ModeCharDevice != 0 {
		fmt.Fprintln(os.Stderr, "Write your message. A line with only a full stop ends it.")
		var b strings.Builder
		for {
			l, err := t.in.ReadString('\n')
			if strings.TrimRight(l, "\r\n") == "." || err != nil {
				return b.String(), nil
			}
			b.WriteString(l)
		}
	}
	b, err := io.ReadAll(t.in)
	return string(b), err
}

func (t *term) post(o engine.Outgoing) error {
	var r struct{ ID string }
	if err := t.call("send", req{"outgoing": o}, &r); err != nil {
		return err
	}
	for {
		var l []engine.Outgoing
		if err := t.call("outbox", req{}, &l); err != nil {
			return err
		}
		var mine *engine.Outgoing
		for i := range l {
			if l[i].ID == r.ID {
				mine = &l[i]
			}
		}
		if mine == nil {
			fmt.Println("Sent.")
			time.Sleep(300 * time.Millisecond) // filing it in Sent follows
			return nil
		}
		if mine.State == "failed" || mine.Tries > 0 {
			var x any
			t.call("cancel", req{"id": r.ID}, &x)
			return errors.New("not sent: " + mine.Error)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (t *term) send(a []string) error {
	d := mime.Draft{}
	people := func(s string) []mime.Address { return mime.Addresses(s) }
	for i := 0; i < len(a); i++ {
		next := func() (string, error) {
			if i++; i >= len(a) {
				return "", fmt.Errorf("%s needs something after it", a[i-1])
			}
			return a[i], nil
		}
		var v string
		var err error
		switch a[i] {
		case "-s":
			d.Subject, err = next()
		case "-c":
			v, err = next()
			d.Cc = append(d.Cc, people(v)...)
		case "-b":
			v, err = next()
			d.Bcc = append(d.Bcc, people(v)...)
		case "-A":
			t.want, err = next()
		case "-a":
			if v, err = next(); err == nil {
				var b []byte
				if b, err = os.ReadFile(v); err == nil {
					d.Files = append(d.Files, mime.File{Name: filepath.Base(v), Type: "application/octet-stream", Data: b})
				}
			}
		default:
			d.To = append(d.To, people(a[i])...)
		}
		if err != nil {
			return err
		}
	}
	as, err := t.mine()
	if err != nil {
		return err
	}
	if len(as) > 1 {
		return errors.New("you have more than one account, so say which with -A")
	}
	if len(d.To)+len(d.Cc)+len(d.Bcc) == 0 {
		return errors.New("say who it's for: thistle-mail send -s Hello someone@example.com")
	}
	if d.Subject == "" && t.shell {
		d.Subject = t.ask("Subject", false)
	}
	if d.Text, err = t.body(); err != nil {
		return err
	}
	if t.shell && strings.TrimSpace(d.Text) == "" {
		return errors.New("nothing written, so nothing was sent")
	}
	return t.post(engine.Outgoing{Account: as[0].ID, Draft: d})
}

func (t *term) reply(a []string) error {
	r, m, err := t.message(a)
	if err != nil {
		return err
	}
	to := m.From
	if len(m.ReplyTo) > 0 {
		to = m.ReplyTo
	}
	if len(to) == 0 {
		return errors.New("there's nobody to reply to")
	}
	fmt.Fprintln(os.Stderr, "To "+names(to))
	b, err := t.body()
	if err != nil {
		return err
	}
	if strings.TrimSpace(b) == "" {
		return errors.New("nothing written, so nothing was sent")
	}
	s := m.Subject
	if !strings.HasPrefix(strings.ToLower(s), "re:") {
		s = "Re: " + s
	}
	quote := "> " + strings.ReplaceAll(strings.TrimSpace(words(&m)), "\n", "\n> ")
	return t.post(engine.Outgoing{Account: r.Account, Reply: &engine.Place{Folder: r.Folder, UID: r.UID}, Draft: mime.Draft{To: to, Subject: s, Text: strings.TrimRight(b, "\n") + "\n\n" + names(m.From) + " wrote:\n" + quote, InReplyTo: m.ID, References: append(m.References, m.ID)}})
}

func (t *term) count() (map[string]uint32, uint32, error) {
	as, err := t.mine()
	if err != nil {
		return nil, 0, err
	}
	out, sum := map[string]uint32{}, uint32(0)
	for _, a := range as {
		var n map[string]uint32
		if err := t.call("unread", req{"account": a.ID, "folders": []string{"INBOX"}}, &n); err != nil {
			return nil, 0, err
		}
		out[a.Email] = n["INBOX"]
		sum += n["INBOX"]
	}
	return out, sum, nil
}

// unread prints one number, handy for a status bar.
func (t *term) unread([]string) error {
	by, n, err := t.count()
	if err != nil {
		return err
	}
	if t.json {
		return t.print(by)
	}
	fmt.Println(n)
	return nil
}

// watch prints a line for each message as it arrives.
func (t *term) watch([]string) error {
	as, err := t.mine()
	if err != nil {
		return err
	}
	top := map[string]uint32{}
	for first := true; ; first = false {
		for _, a := range as {
			var l engine.List
			if err := t.call("list", req{"account": a.ID, "folder": "INBOX", "n": 60}, &l); err != nil {
				fmt.Fprintln(os.Stderr, tame(err.Error()))
				continue
			}
			was := top[a.ID]
			for i := len(l.Heads) - 1; i >= 0; i-- {
				h := l.Heads[i]
				if h.UID > top[a.ID] {
					top[a.ID] = h.UID
				}
				if !first && h.UID > was {
					if t.json {
						b, _ := json.Marshal(h)
						fmt.Println(string(b))
					} else {
						who := h.From.Name
						if who == "" {
							who = h.From.Email
						}
						fmt.Printf("%s  %s\n", flat(who), flat(h.Subject))
					}
				}
			}
		}
		time.Sleep(30 * time.Second)
	}
}
