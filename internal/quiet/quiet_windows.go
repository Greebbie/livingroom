// Package quiet keeps child processes from opening a console window.
package quiet

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// Hide must be called before the command starts. The desktop app has no
// console of its own, so every console child would otherwise get a new one.
func Hide(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
