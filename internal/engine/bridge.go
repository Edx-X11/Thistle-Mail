package engine

import (
	"context"
	"errors"
	"net"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/smtp"
)

// Proton Mail Bridge goes on to the next port when another program has taken its own, so after a restart it can be
// somewhere else. It's known by its certificate, and nothing is sent to a program with any other.
var bridgeIMAP, bridgeSMTP = ports(1143), ports(1025)

func ports(from int) (l []int) {
	for p := from; p < from+8; p++ {
		l = append(l, p)
	}
	return l
}

func (a *Account) onBridge(s imap.Server) bool {
	return a.Provider == "proton" && s.Host == "127.0.0.1" && s.Pin != ""
}

// elsewhere tells whether a failure can mean that Bridge has moved. A refused password or a slow answer can't.
func elsewhere(err error) bool {
	var n net.Error
	return err != nil && !errors.Is(err, imap.ErrAuth) && !(errors.As(err, &n) && n.Timeout())
}

func (e *Engine) moved(id string, in, out int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, x := range e.accounts {
		if x.ID == id && in != 0 {
			x.IMAP.Port = in
		}
		if x.ID == id && out != 0 {
			x.SMTP.Port = out
		}
	}
	e.st.Put("accounts", e.accounts)
}

// connect reaches the incoming server, and follows Bridge when it has moved.
func (e *Engine) connect(ctx context.Context, a *Account) (*imap.Client, error) {
	c, err := imap.Dial(ctx, a.IMAP, func(pin string) { a.IMAP.Pin = pin })
	if !a.onBridge(a.IMAP) || !elsewhere(err) {
		return c, err
	}
	for _, p := range bridgeIMAP {
		s := a.IMAP
		if s.Port = p; p == a.IMAP.Port {
			continue
		}
		if c, no := imap.Dial(ctx, s, nil); no == nil {
			a.IMAP.Port = p
			e.moved(a.ID, p, 0)
			return c, nil
		}
	}
	return nil, err
}

// outgoing finds Bridge's outgoing side before a message is handed over, never after: then it might go twice.
func (e *Engine) outgoing(a *Account, w smtp.Who) {
	if !a.onBridge(a.SMTP) || !elsewhere(smtp.Test(a.SMTP, w, nil)) {
		return
	}
	for _, p := range bridgeSMTP {
		s := a.SMTP
		if s.Port = p; smtp.Test(s, w, nil) == nil {
			a.SMTP.Port = p
			e.moved(a.ID, 0, p)
			return
		}
	}
}
