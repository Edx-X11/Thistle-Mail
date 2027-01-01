// Thistle Mail for computers. Run it on its own, or let the Mac and Windows windows run it with --serve.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/engine"
	"github.com/Edx-X11/Thistle-Mail/internal/keyring"
	"github.com/Edx-X11/Thistle-Mail/internal/store"
	"github.com/Edx-X11/Thistle-Mail/internal/update"
	"github.com/Edx-X11/Thistle-Mail/internal/web"
)

var version = "dev"

var write = func(mailto string) {} // starts a message, once the app is running

func init() { runtime.LockOSThread() } // Linux windows have to live on the first thread

const help = `Thistle Mail %s

  thistle-mail              open the app
  thistle-mail mailto:...   write to someone
  thistle-mail --browser    open it in your browser instead of its own window
  thistle-mail --folder X   keep everything in folder X
  thistle-mail --version

In a terminal:
  thistle-mail add                          add an account
  thistle-mail accounts                     what's set up
  thistle-mail sending                      turn on sending, if Microsoft keeps it off
  thistle-mail list [folder]                newest messages, numbered
  thistle-mail read 3                       read number 3 from that list
  thistle-mail save 3 [where]               save its attachments
  thistle-mail search some words            look in every folder. Also from:morag has:file newer:2w
  thistle-mail send -s Hi -a pic.png to@example.com < text
  thistle-mail reply 3 < text
  thistle-mail archive|delete|junk|star|seen|unseen 3 4
  thistle-mail folders | unread | watch
  thistle-mail export archive > archive.mbox     a whole folder in one file
  thistle-mail import old.mbox [folder]          and back in
  thistle-mail update                       get the newest version
  thistle-mail shell                        all of these at a prompt

  -A me@example.com   use that account      --json   for other programs
`

type running struct {
	Address string `json:"address"`
	Token   string `json:"token"`
}

func folder() (string, error) {
	if d := os.Getenv("THISTLE_MAIL_FOLDER"); d != "" {
		return filepath.Abs(d)
	}
	d, err := os.UserConfigDir()
	return filepath.Join(d, "Thistle Mail"), err
}

var errNone = errors.New("Thistle Mail isn't open")

// ask sends a command to the Thistle Mail that's already open for this folder.
func ask(dir, cmd string, body any) (map[string]any, error) {
	out := map[string]any{}
	return out, tell(dir, cmd, body, &out)
}

func tell(dir, cmd string, body, out any) error {
	b, err := os.ReadFile(filepath.Join(dir, "running.json"))
	if err != nil {
		return errNone
	}
	var r running
	if err := json.Unmarshal(b, &r); err != nil || !strings.HasPrefix(r.Address, "127.0.0.1:") {
		return errNone
	}
	j, _ := json.Marshal(body)
	q, err := http.NewRequest("POST", "http://"+r.Address+"/api/"+cmd, strings.NewReader(string(j)))
	if err != nil {
		return err
	}
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("Authorization", "Bearer "+r.Token)
	c := http.Client{Timeout: 3 * time.Minute, Transport: &http.Transport{Proxy: nil}}
	a, err := c.Do(q)
	if err != nil {
		return errNone // it closed without tidying up
	}
	defer a.Body.Close()
	if a.StatusCode != 200 {
		var no struct{ Error string }
		if json.NewDecoder(a.Body).Decode(&no) != nil || no.Error == "" {
			return errNone
		}
		return errors.New(no.Error)
	}
	return json.NewDecoder(a.Body).Decode(out)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		complain(err)
		os.Exit(1)
	}
}

func run(args []string) error {
	serve, browser, mailto, link := false, false, "", ""
	var words []string // a command for the terminal
	dir, err := folder()
	for i := 0; i < len(args); i++ {
		if a := args[i]; words != nil && a != "--folder" {
			words = append(words, a)
			continue
		}
		switch a := args[i]; {
		case terminal[args[i]] != nil || args[i] == "update" || args[i] == "shell" || args[i] == "-A" || args[i] == "--json":
			words = append(words, a)
		case a == "--serve":
			serve = true
		case a == "--browser":
			browser = true
		case a == "--version":
			fmt.Println("Thistle Mail " + version)
			return nil
		case a == "--help" || a == "-h":
			fmt.Printf(help, version)
			return nil
		case a == "--folder" && i+1 < len(args):
			i++
			dir, err = filepath.Abs(args[i])
		case a == "open" && i+1 < len(args):
			i++
			link = args[i]
		case strings.HasPrefix(strings.ToLower(a), "mailto:"):
			mailto = a
		default:
			return fmt.Errorf("%q isn't something Thistle Mail knows. Try --help", a)
		}
	}
	if err != nil {
		return err
	}
	if link != "" {
		if _, err := ask(dir, "open", map[string]string{"url": link}); err != nil {
			return open(link)
		}
		return nil
	}
	if mailto != "" {
		if _, err := ask(dir, "mailto", map[string]string{"url": mailto}); err == nil {
			return nil
		}
	}
	if len(words) == 1 && words[0] == "update" {
		return updated(dir)
	}
	if words != nil {
		return inTerminal(dir, words)
	}
	if r, err := ask(dir, "show", map[string]string{}); err == nil { // one at a time per folder
		if serve && r["window"] == true {
			fmt.Println(`{"already":true}`)
			return nil
		}
		if serve { // a terminal has it open: show its mail, and leave when the window does
			j, _ := json.Marshal(map[string]any{"url": r["url"]})
			fmt.Println(string(j))
			io.Copy(io.Discard, os.Stdin)
			return nil
		}
		if browser || !canWindow() || r["window"] != true {
			return window(fmt.Sprint(r["url"]), browser || !canWindow())
		}
		return nil
	}
	s, done, err := start(dir)
	if err != nil {
		return err
	}
	up := s.Up
	defer func() { // the very last thing, with nothing open any more
		done()
		if err := up.Finish(); err != nil {
			fmt.Fprintln(os.Stderr, "The update didn't go in: "+err.Error())
		}
	}()
	if mailto != "" {
		s.Mailto(mailto)
	}
	write = s.Mailto
	s.E.Start()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	if serve { // the window talks to us in lines: {"url":...} once, then {"show":true} when it should come forward
		s.Show = func() { fmt.Println(`{"show":true}`) }
		s.Quit = func() { fmt.Println(`{"quit":true}`) } // the window closes, and that ends us
		j, _ := json.Marshal(map[string]string{"url": s.URL()})
		fmt.Println(string(j))
		gone := make(chan bool, 1)
		go func() { io.Copy(io.Discard, bufio.NewReader(os.Stdin)); gone <- true }()
		select {
		case <-gone:
		case <-stop:
		}
		return nil
	}
	if !browser && canWindow() {
		go func() { <-stop; quit() }()
		s.Show, s.Quit = show, quit
		return window(s.URL(), false)
	}
	if err := window(s.URL(), true); err != nil {
		fmt.Println("Open this in your browser: " + s.URL())
	}
	s.Show = func() { window(s.URL(), true) }
	leave := make(chan bool, 1)
	s.Quit = func() {
		select {
		case leave <- true:
		default:
		}
	}
	for { // in a browser there's no window to close, so stop once its page has been shut for a while
		select {
		case <-stop:
			return nil
		case <-leave:
			return nil
		case <-time.After(5 * time.Second):
			if s.Alone() > 90*time.Second {
				return nil
			}
		}
	}
}

// start opens the mail in this folder and answers other Thistle Mails that ask for it. done puts everything away.
func start(dir string) (s *web.Server, done func(), err error) {
	key, where, err := keyring.Key(dir)
	if err != nil {
		return nil, nil, err
	}
	st, err := store.Open(dir, key)
	if err != nil {
		return nil, nil, err
	}
	e, err := engine.New(st)
	if err != nil {
		return nil, nil, err
	}
	s = web.New(e, web.Info{Version: version, Key: where, Thistle: thistle() != ""})
	s.Open, s.Up = open, update.New(version, dir, runtime.GOOS)
	if err := s.Start("127.0.0.1:0"); err != nil {
		return nil, nil, err
	}
	note := filepath.Join(dir, "running.json")
	b, _ := json.Marshal(running{s.Address(), s.Token})
	if err := os.WriteFile(note, b, 0o600); err != nil {
		return nil, nil, err
	}
	return s, func() {
		e.Drain(12 * time.Second)
		os.Remove(note)
		e.Close()
	}, nil
}

// updated is the terminal's way to the newest version.
func updated(dir string) error {
	up := update.New(version, dir, runtime.GOOS)
	s, err := up.Look(context.Background())
	if err != nil {
		return err
	}
	if s.New == "" {
		fmt.Println("You have the newest version, " + version + ".")
		return nil
	}
	if s.How == "hand" {
		fmt.Println("Thistle Mail " + s.New + " is out. This copy can't update itself, so get it the way you got this one, or from\nhttps://github.com/Edx-X11/Thistle-Mail/releases/latest")
		return nil
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		if _, err := ask(dir, "pages", map[string]string{}); err == nil {
			return errors.New("close Thistle Mail first, or update it from its Settings")
		}
	}
	fmt.Println("Getting " + s.New + "...")
	if _, err := up.Get(context.Background(), s.New); err != nil {
		return err
	}
	if err := up.Finish(); err != nil {
		return err
	}
	fmt.Println("Thistle Mail " + s.New + " is in.")
	return nil
}
