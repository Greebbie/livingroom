//go:build !windows

package quiet

import (
	"context"
	"os/exec"
)

// Command is exec.CommandContext for a program that needs no window.
func Command(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
	return exec.CommandContext(ctx, name, args...), nil
}
