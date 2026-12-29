//go:build !windows

package update

import (
	"os/exec"
	"syscall"
)

// detach lets the installer outlive the app: launchd may end what is left of an app's process group.
func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
