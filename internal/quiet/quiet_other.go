//go:build !windows

// Package quiet keeps child processes from opening a console window.
package quiet

import "os/exec"

// Hide does nothing here: only Windows opens consoles for children.
func Hide(*exec.Cmd) {}
