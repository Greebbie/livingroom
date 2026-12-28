//go:build !windows

package userpath

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const mark = "__LIVINGROOM_PATH__"

// wait is how long the user's shell may take to start. Some load a lot.
var wait = 5 * time.Second

// theirs asks the user's login shell, which reads the files they edit.
func theirs() []string {
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	// printenv, because fish keeps PATH as a list.
	cmd := exec.CommandContext(ctx, sh, "-ilc", "echo "+mark+"; /usr/bin/printenv PATH; echo "+mark)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // no terminal to grab, and one group to kill
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	out, _ := cmd.Output()
	parts := strings.Split(string(out), mark)
	if len(parts) < 3 {
		return nil
	}
	return filepath.SplitList(strings.TrimSpace(parts[1]))
}

func common(home string) []string {
	return existing(home, ".local/bin", "bin", "/opt/homebrew/bin", "/usr/local/bin",
		".opencode/bin", ".volta/bin", ".bun/bin", ".npm-global/bin", ".npm/bin", "Library/pnpm", ".local/share/pnpm",
		".nvm/versions/node/*/bin", ".local/share/fnm/aliases/default/bin", "Library/Application Support/fnm/aliases/default/bin",
		".asdf/shims", ".local/share/mise/shims", ".cargo/bin", ".deno/bin", "/opt/local/bin")
}
