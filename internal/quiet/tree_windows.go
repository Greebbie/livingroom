package quiet

import (
	"os/exec"
	"strconv"
)

// Group does nothing here: taskkill finds the children by itself.
func Group(*exec.Cmd) {}

// KillTree ends a command and everything it started. npm installs a .cmd
// wrapper; killing only that would leave node running.
func KillTree(cmd *exec.Cmd) error {
	kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	Hide(kill)
	kill.Run()
	return cmd.Process.Kill()
}
