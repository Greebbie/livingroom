//go:build !windows

package quiet

import (
	"os/exec"
	"syscall"
)

// Group lets KillTree reach what the command starts. Call before it starts.
func Group(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// KillTree ends a command started with Group and everything it started.
func KillTree(cmd *exec.Cmd) error {
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	return cmd.Process.Kill()
}
