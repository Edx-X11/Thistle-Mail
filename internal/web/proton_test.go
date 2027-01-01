package web

import (
	"fmt"
	"net"
	"testing"
)

func TestFindingBridge(t *testing.T) {
	say := func(line string) int {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				fmt.Fprintf(c, "%s\r\n", line)
				c.Close()
			}
		}()
		return l.Addr().(*net.TCPAddr).Port
	}
	was, i, s := bridgeProgram, bridgeIMAP, bridgeSMTP
	defer func() { bridgeProgram, bridgeIMAP, bridgeSMTP = was, i, s }()
	bridgeProgram = func() []string { return nil }
	other, mine, out := say("* OK Dovecot ready"), say("* OK [CAPABILITY IMAP4rev1] Proton Mail Bridge 3.2 - gluon session ID 1"), say("220 127.0.0.1 ESMTP Service Ready")
	bridgeSMTP = out
	bridgeIMAP = mine
	if b := findBridge(); !b.Running || b.IMAP != mine || b.SMTP != out || b.Installed {
		t.Fatal(b)
	}
	bridgeIMAP = other
	if b := findBridge(); b.IMAP == other {
		t.Fatal("took another mail server for Bridge")
	}
	if openBridge() == nil {
		t.Fatal("started nothing")
	}
}
