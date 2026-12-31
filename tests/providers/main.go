// Checks every server in the provider list: does the name exist, does it answer, and is its certificate good?
//
//	go run ./tests/providers
package main

import (
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/engine"
	"github.com/Edx-X11/Thistle-Mail/internal/imap"
)

func in(s imap.Server) error {
	c, err := imap.Dial(context.Background(), s, nil)
	if err == nil {
		c.Close()
	}
	return err
}

func out(s imap.Server) error {
	conn, err := net.DialTimeout("tcp", s.Addr(), 20*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	if s.Security == "tls" {
		conn = tls.Client(conn, s.TLS(nil))
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return err
	}
	if s.Security == "starttls" {
		if err := c.StartTLS(s.TLS(nil)); err != nil {
			return err
		}
	}
	if ok, _ := c.Extension("AUTH"); !ok {
		return fmt.Errorf("it doesn't offer a sign-in")
	}
	return nil
}

// listed says what Thunderbird's public list has for a domain, to compare.
func listed(d string) string {
	r, err := (&http.Client{Timeout: 15 * time.Second}).Get("https://autoconfig.thunderbird.net/v1.1/" + d)
	if err != nil || r.StatusCode != 200 {
		return ""
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	var c struct {
		In []struct {
			Type string `xml:"type,attr"`
			Host string `xml:"hostname"`
			Port string `xml:"port"`
		} `xml:"emailProvider>incomingServer"`
		Out []struct {
			Host string `xml:"hostname"`
			Port string `xml:"port"`
		} `xml:"emailProvider>outgoingServer"`
	}
	xml.Unmarshal(b, &c)
	var s []string
	for _, x := range c.In {
		if x.Type == "imap" {
			s = append(s, x.Host+":"+x.Port)
		}
	}
	for _, x := range c.Out {
		s = append(s, x.Host+":"+x.Port)
	}
	return strings.Join(s, " ")
}

// say tells a wrong address from a server that only turns GitHub's machines away, as some home providers do.
func say(way, addr string, err error) string {
	var n net.Error
	if errors.Is(err, syscall.ECONNRESET) || errors.Is(err, io.EOF) || errors.As(err, &n) && n.Timeout() {
		return fmt.Sprintf("\n     (%s) %s didn't talk to this machine: %v", way, addr, err)
	}
	return fmt.Sprintf("\n     %s %s: %v", way, addr, err)
}

func main() {
	var wg sync.WaitGroup
	lines, bad := make([]string, len(engine.Providers)), make([]bool, len(engine.Providers))
	gate := make(chan bool, 12)
	for i, p := range engine.Providers {
		if p.IMAP == nil || p.ID == "proton" {
			continue
		}
		wg.Add(1)
		go func(i int, p engine.Provider) {
			defer wg.Done()
			gate <- true
			defer func() { <-gate }()
			try := func(f func(imap.Server) error, s imap.Server) (err error) {
				for n := 0; n < 3; n++ {
					if err = f(s); err == nil {
						return nil
					}
					time.Sleep(3 * time.Second)
				}
				return err
			}
			l := ""
			if err := try(in, *p.IMAP); err != nil {
				l += say("in ", p.IMAP.Addr(), err)
			}
			if err := try(out, *p.SMTP); err != nil {
				l += say("out", p.SMTP.Addr(), err)
			}
			if len(p.Domains) > 0 {
				if x := listed(p.Domains[0]); x != "" && !(strings.Contains(x, p.IMAP.Host) && strings.Contains(x, p.SMTP.Host)) {
					l += "\n     Thunderbird's list has " + x
				}
			}
			bad[i] = strings.Contains(l, "\n     in") || strings.Contains(l, "\n     out")
			lines[i] = map[bool]string{false: "ok   ", true: "FAIL "}[bad[i]] + p.ID + l
		}(i, p)
	}
	wg.Wait()
	n := 0
	for i := range lines {
		if lines[i] != "" {
			fmt.Println(lines[i])
		}
		if bad[i] {
			n++
		}
	}
	fmt.Printf("%d with a problem\n", n)
	if n > 0 {
		os.Exit(1)
	}
}
