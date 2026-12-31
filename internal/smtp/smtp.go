// Package smtp hands a message to an outgoing mail server.
package smtp

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
)

type login struct{ user, pass string }

func (l login) Start(*smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }
func (l login) Next(from []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.HasPrefix(strings.ToLower(string(from)), "user") {
		return []byte(l.user), nil
	}
	return []byte(l.pass), nil
}

type plain struct{ user, pass string }

func (p plain) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + p.user + "\x00" + p.pass), nil
}
func (plain) Next([]byte, bool) ([]byte, error) { return nil, nil }

type bearer struct{ user, token string }

func (b bearer) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "XOAUTH2", []byte("user=" + b.user + "\x01auth=Bearer " + b.token + "\x01\x01"), nil
}
func (bearer) Next(_ []byte, more bool) ([]byte, error) {
	if more { // an error report: an empty line gets the real reply
		return []byte{}, nil
	}
	return nil, nil
}

type Who struct{ User, Pass, Token string }

// ErrMaybe means the connection broke after the whole message was handed over, so it may have gone.
var ErrMaybe = errors.New("the connection dropped at the last moment, so this may have been sent. Check your Sent folder before trying again")

// Permanent tells whether trying again would only fail again.
func Permanent(err error) bool {
	var p *textproto.Error
	return errors.Is(err, imap.ErrAuth) || errors.Is(err, ErrMaybe) || errors.As(err, &p) && p.Code >= 500
}

func connect(s imap.Server, w Who, learn func(string)) (*smtp.Client, net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: 20 * time.Second}).Dial("tcp", s.Addr())
	if err != nil {
		return nil, nil, err
	}
	conn.SetDeadline(time.Now().Add(60 * time.Second))
	fail := func(err error) (*smtp.Client, net.Conn, error) { conn.Close(); return nil, nil, err }
	raw := conn
	if s.Security != "starttls" {
		conn = tls.Client(conn, s.TLS(learn))
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return fail(err)
	}
	if err := c.Hello("localhost"); err != nil {
		return fail(err)
	}
	if s.Security == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fail(errors.New("the outgoing server doesn't offer encryption, so nothing was sent to it"))
		}
		if err := c.StartTLS(s.TLS(learn)); err != nil {
			return fail(err)
		}
	}
	_, kinds := c.Extension("AUTH")
	kinds = " " + strings.ToUpper(kinds) + " "
	var a smtp.Auth = plain{w.User, w.Pass}
	if w.Token != "" {
		a = bearer{w.User, w.Token}
	} else if !strings.Contains(kinds, " PLAIN ") && strings.Contains(kinds, " LOGIN ") {
		a = login{w.User, w.Pass}
	}
	if err := c.Auth(a); err != nil {
		var p *textproto.Error
		if errors.As(err, &p) && p.Code >= 500 {
			err = fmt.Errorf("%w: %s", imap.ErrAuth, p.Msg)
		}
		return fail(err)
	}
	return c, raw, nil
}

// Test signs in and leaves again.
func Test(s imap.Server, w Who, learn func(string)) error {
	c, _, err := connect(s, w, learn)
	if err != nil {
		return err
	}
	c.Quit()
	return nil
}

func Send(s imap.Server, w Who, from string, to []string, msg []byte) error {
	c, conn, err := connect(s, w, nil)
	if err != nil {
		return err
	}
	defer c.Close()
	// big attachments on a slow line need longer: allow for 20 kB a second
	conn.SetDeadline(time.Now().Add(2*time.Minute + time.Duration(len(msg)/20000)*time.Second))
	if err := c.Mail(from); err != nil {
		return err
	}
	for _, t := range to {
		if err := c.Rcpt(t); err != nil {
			return fmt.Errorf("%s: %w", t, err)
		}
	}
	d, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := d.Write(msg); err != nil {
		return err
	}
	if err := d.Close(); err != nil {
		var p *textproto.Error
		if errors.As(err, &p) {
			return err
		}
		return ErrMaybe
	}
	c.Quit()
	return nil
}
