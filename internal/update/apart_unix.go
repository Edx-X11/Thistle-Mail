//go:build !windows

package update

import (
	"os/exec"
	"syscall"
)

// apart lets the new one live on when the terminal or window that started us goes.
func apart(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
