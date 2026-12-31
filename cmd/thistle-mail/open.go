package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// thistle finds the Thistle browser, or gives "".
func thistle() string {
	var try []string
	switch runtime.GOOS {
	case "darwin":
		h, _ := os.UserHomeDir()
		try = []string{"/Applications/Thistle.app", filepath.Join(h, "Applications/Thistle.app")}
	case "windows":
		for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
			if d := os.Getenv(v); d != "" {
				try = append(try, filepath.Join(d, "Thistle", "thistle.exe"), filepath.Join(d, "Programs", "Thistle", "thistle.exe"))
			}
		}
	default:
		if p, err := exec.LookPath("thistle"); err == nil {
			return p
		}
		h, _ := os.UserHomeDir()
		try = []string{"/opt/thistle/thistle", filepath.Join(h, "thistle/thistle"), filepath.Join(h, ".local/share/thistle/thistle")}
	}
	for _, p := range try {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// open shows a link in Thistle when it's installed, otherwise in the usual browser.
func open(u string) error {
	low := strings.ToLower(u)
	if !strings.HasPrefix(low, "https://") && !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "tel:") {
		return errors.New("only web links open from here")
	}
	t := thistle()
	if strings.HasPrefix(low, "tel:") {
		t = ""
	}
	var c *exec.Cmd
	switch {
	case runtime.GOOS == "darwin" && t != "":
		c = exec.Command("/usr/bin/open", "-a", t, u)
	case runtime.GOOS == "darwin":
		c = exec.Command("/usr/bin/open", u)
	case t != "":
		c = exec.Command(t, u)
	case runtime.GOOS == "windows":
		c = exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", u)
	default:
		c = exec.Command("xdg-open", u)
	}
	if err := c.Start(); err != nil {
		return errors.New("the browser couldn't be opened")
	}
	go c.Wait()
	return nil
}

// inBrowser opens the app as a window of a browser that can do that, or else as a tab.
func inBrowser(u string) error {
	if runtime.GOOS == "linux" || runtime.GOOS == "freebsd" {
		for _, b := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "brave-browser", "microsoft-edge", "chrome"} {
			if p, err := exec.LookPath(b); err == nil {
				c := exec.Command(p, "--app="+u)
				if c.Start() == nil {
					go c.Wait()
					return nil
				}
			}
		}
	}
	return open(u)
}
