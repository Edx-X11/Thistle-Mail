package web

import (
	"bufio"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Bridge is how things stand with Proton Mail Bridge, the only way Proton lets other apps in.
type Bridge struct {
	Running   bool `json:"running"`
	Installed bool `json:"installed"`
	IMAP      int  `json:"imap"`
	SMTP      int  `json:"smtp"`
}

// where Bridge listens. When a port is taken it goes on to the next ones.
var bridgeIMAP, bridgeSMTP = 1143, 1025

// bridgeProgram gives the command that opens Bridge, or nothing when it isn't here.
var bridgeProgram = func() []string {
	is := func(p string) bool { _, err := os.Stat(p); return err == nil }
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		for _, v := range []string{"ProgramW6432", "ProgramFiles", "LocalAppData"} {
			if p := filepath.Join(os.Getenv(v), "Proton AG", "Proton Mail Bridge", "proton-bridge.exe"); os.Getenv(v) != "" && is(p) {
				return []string{p}
			}
		}
	case "darwin":
		for _, p := range []string{"/Applications/Proton Mail Bridge.app", filepath.Join(home, "Applications/Proton Mail Bridge.app")} {
			if is(p) {
				return []string{"/usr/bin/open", p}
			}
		}
	case "linux":
		if p, err := exec.LookPath("protonmail-bridge"); err == nil {
			return []string{p}
		}
		const id = "ch.protonmail.protonmail-bridge"
		for _, d := range []string{"/var/lib/flatpak/app/", filepath.Join(home, ".local/share/flatpak/app/")} {
			if is(d + id) {
				return []string{"flatpak", "run", id}
			}
		}
	}
	return nil
}

// greeting gives the first line a program on this computer says, or nothing.
func greeting(port int) string {
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 300*time.Millisecond)
	if err != nil {
		return ""
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(700 * time.Millisecond))
	l, _ := bufio.NewReaderSize(c, 2048).ReadSlice('\n')
	return string(l)
}

func findBridge() Bridge {
	b := Bridge{Installed: bridgeProgram() != nil}
	for p := bridgeIMAP; p < bridgeIMAP+6 && b.IMAP == 0; p++ {
		if g := greeting(p); strings.HasPrefix(g, "* OK") && strings.Contains(g, "Bridge") {
			b.IMAP, b.Running = p, true
		}
	}
	for p := bridgeSMTP; b.Running && p < bridgeSMTP+6 && b.SMTP == 0; p++ {
		if strings.HasPrefix(greeting(p), "220 ") {
			b.SMTP = p
		}
	}
	return b
}

func openBridge() error {
	a := bridgeProgram()
	if a == nil {
		return errors.New("Proton Mail Bridge isn't on this computer")
	}
	c := exec.Command(a[0], a[1:]...)
	if err := c.Start(); err != nil {
		return errors.New("Proton Mail Bridge didn't start")
	}
	go c.Wait()
	return nil
}
