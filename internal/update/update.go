// Package update looks for a newer Thistle Mail on GitHub, fetches it, checks it, and puts it in place.
package update

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Test is an address to update from in place of GitHub. Only the builds that try updating out set it, with -ldflags.
var Test = ""

const (
	home = "https://github.com/Edx-X11/Thistle-Mail/releases"
	api  = "https://api.github.com/repos/Edx-X11/Thistle-Mail/releases/latest"
	most = 400 << 20
)

// How a new version gets in depends on how this one did.
const (
	byHand  = "hand"    // a package manager looks after it, or nothing here can: say so and no more
	swap    = "swap"    // one program in a folder of the person's own: replaced at once, used from the next start
	setup   = "setup"   // the Windows installer, run as the app closes
	bundle  = "bundle"  // a Mac app, exchanged as it closes
	android = "android" // handed to Android, which checks the signature and asks
)

type State struct {
	Now   string `json:"now"`
	New   string `json:"new"` // empty when there's nothing newer
	How   string `json:"how"`
	Ready bool   `json:"ready"`
}

type Updater struct {
	Version string
	dir     string // where downloads wait
	how     string
	target  string // what gets replaced
	asset   func(v string) string
	web     *http.Client

	get   sync.Mutex // one download at a time
	mu    sync.Mutex
	ready string // the version that's waiting to go in, or is in already
	again bool   // open the app again afterwards
	after func() error
}

var number = regexp.MustCompile(`^v?(\d{1,4})\.(\d{1,4})\.(\d{1,4})$`)

// Newer compares two plain versions. Anything else, such as a build of someone's own, is never newer or older.
func Newer(a, b string) bool {
	x, y := number.FindStringSubmatch(a), number.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i < 4; i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}

// New works out how this copy was installed. dir is the folder the mail is kept in.
func New(version, dir, platform string) *Updater {
	u := &Updater{Version: version, dir: filepath.Join(dir, "update"), how: byHand}
	u.web = &http.Client{Timeout: 20 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 8 || r.URL.Scheme != "https" && Test == "" {
			return errors.New("that download leads somewhere it shouldn't")
		}
		return nil
	}}
	if number.MatchString(version) {
		u.find(platform)
	}
	if b, err := os.ReadFile(u.note()); err == nil && !Newer(string(b), version) { // it went in
		os.RemoveAll(u.dir)
	}
	return u
}

func (u *Updater) note() string { return filepath.Join(u.dir, "trying") }

func (u *Updater) find(platform string) {
	name := func(end string) func(string) string {
		return func(v string) string { return "thistle-mail-" + v + "-" + end }
	}
	switch platform {
	case "android":
		u.how, u.asset = android, name("android.apk")
		return
	case "ios":
		return
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return
	}
	in := filepath.Dir(exe)
	switch runtime.GOOS {
	case "windows":
		if _, err := os.Stat(filepath.Join(in, "unins000.exe")); err == nil {
			arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
			u.how, u.target, u.asset = setup, in, name("windows-"+arch+"-setup.exe")
		}
	case "darwin":
		app := filepath.Dir(filepath.Dir(in))
		// opened straight from the download, a Mac runs a copy from a place that can't be written to
		if strings.HasSuffix(app, ".app") && !strings.HasPrefix(app, "/Volumes/") && !strings.Contains(app, "/AppTranslocation/") && writable(filepath.Dir(app)) {
			u.how, u.target, u.asset = bundle, app, name("macos.dmg")
		}
	default:
		if a := os.Getenv("APPIMAGE"); a != "" {
			if a, err = filepath.EvalSymlinks(a); err == nil && strings.HasPrefix(exe, filepath.Clean(os.Getenv("APPDIR"))+"/") && writable(filepath.Dir(a)) {
				arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
				u.how, u.target, u.asset = swap, a, func(v string) string { return "thistle-mail-" + v + "-" + arch + ".AppImage" }
			}
			return
		}
		// install.sh puts the program in a folder called bin. Anywhere else it's someone's own build, or a system's package
		if filepath.Base(exe) == "thistle-mail" && filepath.Base(in) == "bin" && in != "/usr/bin" && in != "/bin" && !strings.HasPrefix(in, "/nix/") && !strings.HasPrefix(in, "/snap/") && !strings.HasPrefix(in, "/app/") && writable(in) {
			u.how, u.target, u.asset = swap, exe, name(runtime.GOOS+"-"+runtime.GOARCH+".tar.gz")
		}
	}
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".thistle-mail-*")
	if err != nil {
		return false
	}
	f.Close()
	return os.Remove(f.Name()) == nil
}

func (u *Updater) state(v string) State {
	u.mu.Lock()
	defer u.mu.Unlock()
	s := State{Now: u.Version, How: u.how}
	if Newer(v, u.Version) {
		s.New, s.Ready = v, u.ready == v
		if b, err := os.ReadFile(u.note()); err == nil && string(b) == v && !s.Ready && u.how != android { // it didn't go in the last time
			s.How = byHand
		}
	}
	return s
}

func (u *Updater) ask(ctx context.Context, to string) (*http.Response, error) {
	q, err := http.NewRequestWithContext(ctx, "GET", to, nil)
	if err != nil {
		return nil, err
	}
	q.Header.Set("User-Agent", "Thistle-Mail")
	r, err := u.web.Do(q)
	if err != nil {
		return nil, errors.New("GitHub couldn't be reached. Try again later")
	}
	if r.StatusCode != 200 {
		r.Body.Close()
		return r, fmt.Errorf("GitHub said: %s", r.Status)
	}
	return r, nil
}

// Look asks which version is the newest.
func (u *Updater) Look(ctx context.Context) (State, error) {
	ctx, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	to := api
	if Test != "" {
		to = Test + "/latest"
	}
	r, err := u.ask(ctx, to)
	if r != nil && r.StatusCode == 404 { // nothing is out yet
		return u.state(""), nil
	}
	if err != nil {
		return u.state(""), err
	}
	defer r.Body.Close()
	var x struct {
		Tag string `json:"tag_name"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&x) != nil || !number.MatchString(x.Tag) {
		return u.state(""), errors.New("GitHub sent something unexpected")
	}
	return u.state(strings.TrimPrefix(x.Tag, "v")), nil
}

// Get fetches a version, checks it and gets it ready.
func (u *Updater) Get(ctx context.Context, v string) (State, error) {
	u.get.Lock()
	defer u.get.Unlock()
	if s := u.state(v); !number.MatchString(v) || s.New == "" || s.Ready {
		return s, nil
	} else if u.how == byHand {
		return s, errors.New("this copy can't update itself")
	}
	err := u.prepare(ctx, v)
	if err == nil {
		u.mu.Lock()
		u.ready = v
		u.mu.Unlock()
	}
	return u.state(v), err
}

func (u *Updater) prepare(ctx context.Context, v string) error {
	name := u.asset(v)
	sum, err := u.sum(ctx, v, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(u.dir, 0o700); err != nil {
		return err
	}
	file := filepath.Join(u.dir, name)
	if u.how == android {
		file = filepath.Join(u.dir, "update.apk") // the name its other half looks for
	}
	if hash(file) != sum {
		old, _ := filepath.Glob(filepath.Join(u.dir, "*"))
		for _, f := range old {
			if f != u.note() {
				os.RemoveAll(f)
			}
		}
		if err := u.fetch(ctx, v, name, file, sum); err != nil {
			return err
		}
	}
	switch u.how {
	case android:
		return os.WriteFile(u.note(), []byte(v), 0o600)
	case setup:
		u.later(v, func() error { return u.runSetup(file) })
		return nil
	case bundle:
		return u.unpackMac(ctx, v, file)
	}
	return u.replace(v, file)
}

// later keeps the last step for when the app has closed. The note tells the next start whether it worked.
func (u *Updater) later(v string, f func() error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.after = func() error {
		if err := os.WriteFile(u.note(), []byte(v), 0o600); err != nil {
			return err
		}
		return f()
	}
}

func (u *Updater) from(v, name string) string {
	if Test != "" {
		return Test + "/download/v" + v + "/" + name
	}
	return home + "/download/v" + v + "/" + name
}

func (u *Updater) sum(ctx context.Context, v, name string) (string, error) {
	r, err := u.ask(ctx, u.from(v, "SHA256SUMS"))
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	l := bufio.NewScanner(io.LimitReader(r.Body, 1<<20))
	for l.Scan() {
		if f := strings.Fields(l.Text()); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", errors.New("that version has no download for this system")
}

func hash(file string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (u *Updater) fetch(ctx context.Context, v, name, file, sum string) error {
	r, err := u.ask(ctx, u.from(v, name))
	if err != nil {
		return err
	}
	defer r.Body.Close()
	part := file + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(part)
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(r.Body, most))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return errors.New("the download stopped half-way. It starts again next time")
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		return errors.New("the download isn't what it should be, so it was thrown away")
	}
	return os.Rename(part, file)
}

// runs makes sure a new program starts on this computer before it replaces one that does.
func runs(ctx context.Context, program, v string) error {
	ctx, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	c := exec.CommandContext(ctx, program, "--version")
	c.Env = append(os.Environ(), "APPIMAGE_EXTRACT_AND_RUN=1")
	b, err := c.Output()
	if err != nil || !strings.Contains(string(b), v) {
		return errors.New("the new version doesn't start on this computer, so the old one stays")
	}
	return nil
}

// replace exchanges a single program. The one that's running carries on until it's closed.
func (u *Updater) replace(v, file string) error {
	fresh := filepath.Join(filepath.Dir(u.target), "."+filepath.Base(u.target)+".new")
	defer os.Remove(fresh)
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer in.Close()
	var from io.Reader = in
	if strings.HasSuffix(file, ".tar.gz") {
		if from, err = inside(in); err != nil {
			return err
		}
	}
	os.Remove(fresh)
	out, err := os.OpenFile(fresh, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, io.LimitReader(from, most))
	if err == nil {
		err = out.Sync()
	}
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if s, err := os.Stat(u.target); err == nil {
		os.Chmod(fresh, s.Mode().Perm()|0o100)
	}
	if err := runs(context.Background(), fresh, v); err != nil {
		os.WriteFile(u.note(), []byte(v), 0o600)
		return err
	}
	if err := os.Rename(fresh, u.target); err != nil {
		return err
	}
	return os.RemoveAll(u.dir)
}

func inside(r io.Reader) (io.Reader, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if err != nil {
			return nil, errors.New("the download has no program in it")
		}
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == "thistle-mail" {
			return t, nil
		}
	}
}

func (u *Updater) unpackMac(ctx context.Context, v, file string) error {
	in := filepath.Dir(u.target)
	fresh, old, disk := filepath.Join(in, ".thistle-mail-new.app"), filepath.Join(in, ".thistle-mail-old.app"), filepath.Join(u.dir, "disk")
	os.RemoveAll(fresh)
	os.RemoveAll(old)
	if err := os.MkdirAll(disk, 0o700); err != nil {
		return err
	}
	run := func(a ...string) error {
		if b, err := exec.CommandContext(ctx, a[0], a[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("the new version couldn't be unpacked: %s", strings.TrimSpace(string(b)))
		}
		return nil
	}
	if err := run("/usr/bin/hdiutil", "attach", "-nobrowse", "-readonly", "-mountpoint", disk, file); err != nil {
		return err
	}
	err := run("/usr/bin/ditto", filepath.Join(disk, "Thistle Mail.app"), fresh)
	exec.Command("/usr/bin/hdiutil", "detach", "-force", disk).Run()
	if err == nil {
		err = run("/usr/bin/codesign", "--verify", "--deep", "--strict", fresh)
	}
	if err == nil {
		err = runs(ctx, filepath.Join(fresh, "Contents/MacOS/thistle-mail"), v)
	}
	if err != nil {
		os.RemoveAll(fresh)
		return err
	}
	u.later(v, func() error {
		if err := os.Rename(u.target, old); err != nil {
			return err
		}
		if err := os.Rename(fresh, u.target); err != nil {
			os.Rename(old, u.target)
			return err
		}
		os.RemoveAll(old)
		return nil
	})
	return nil
}

func (u *Updater) runSetup(file string) error {
	a := []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/CLOSEAPPLICATIONS"}
	if u.again {
		a = append(a, "/relaunch=1")
	}
	return exec.Command(file, a...).Start()
}

// Again has the app opened once more after it closes.
func (u *Updater) Again() { u.mu.Lock(); u.again = true; u.mu.Unlock() }

// Finish does what has to wait until the app is closed. It's the last thing the program does.
func (u *Updater) Finish() error {
	u.mu.Lock()
	f, again := u.after, u.again
	u.after, u.again = nil, false
	u.mu.Unlock()
	var err error
	if f != nil {
		u.again = again
		err = f()
	}
	if !again || u.how == setup && f != nil && err == nil { // the installer opens it itself
		return err
	}
	var c *exec.Cmd
	switch {
	case runtime.GOOS == "darwin" && u.target != "":
		c = exec.Command("/usr/bin/open", "-n", u.target)
	case runtime.GOOS == "windows":
		c = exec.Command(filepath.Join(u.target, "Thistle Mail.exe"))
	default:
		c = exec.Command(u.target)
		for _, e := range os.Environ() { // an AppImage tells its programs where it was unpacked, and that's gone now
			if k, _, _ := strings.Cut(e, "="); k != "APPIMAGE" && k != "APPDIR" && k != "ARGV0" && k != "OWD" {
				c.Env = append(c.Env, e)
			}
		}
		apart(c)
	}
	if e := c.Start(); err == nil {
		err = e
	}
	return err
}
