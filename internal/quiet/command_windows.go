package quiet

import (
	"context"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Command is exec.CommandContext for a program that needs no window. If name
// turns out to be a batch file, its arguments are quoted for cmd.exe.
func Command(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	Hide(cmd)
	if cmd.Err != nil || !isBatch(cmd.Path) {
		return cmd, nil
	}
	line, err := batchLine(cmd.Path, args)
	if err != nil {
		return nil, err
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	cmd.Path = filepath.Join(system, "cmd.exe")
	cmd.SysProcAttr.CmdLine = line
	return cmd, nil
}
