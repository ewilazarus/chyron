package update

import (
	"os/exec"
	"syscall"
)

// detach keeps PowerShell from opening a console window.
func detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
