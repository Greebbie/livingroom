package executor

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// Stand-ins that answer the way the real ones do.
func TestWhatCLIsSayAboutThemselves(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-ins are shell scripts")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	put := func(name, script string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
		checked.Clear()
	}
	check := func(e Executor) Status { return Check(context.Background(), e) }
	if s := check(Codex()); s.Found {
		t.Fatal(s)
	}
	const codex = `case "$1 $2" in
"--version ") echo codex-cli 1.2.3;;
"login status") exit LOGIN;;
"app-server ") while read -r l; do case $l in *'"id":2'*) echo '{"id":2,"result":{"data":[{"id":"m-a"},{"id":"m-b","hidden":true}]}}';; esac; done;;
esac`
	put("codex", codex)
	put("codex", strings.ReplaceAll(codex, "LOGIN", "0"))
	from := time.Now()
	if s := check(Codex()); s.Login != SignedIn || s.Version != "1.2.3" || !slices.Equal(s.Models, []string{"m-a"}) || time.Since(from) > askTime/2 {
		t.Fatal(s, time.Since(from))
	}
	put("codex", strings.ReplaceAll(codex, "LOGIN", "1"))
	if s := check(Codex()); s.Login != SignedOut || s.Models != nil {
		t.Fatal(s)
	}
	put("claude", `[ "$1" = --version ] && echo "2.0.1 (Claude Code)" || { echo '{"loggedIn": false}'; exit 1; }`)
	if s := check(Claude()); s.Login != SignedOut {
		t.Fatal(s)
	}
	put("claude", `[ "$1" = --version ] && echo "1.0.0 (Claude Code)" || { echo "unknown command" >&2; exit 2; }`)
	if s := check(Claude()); s.Login != "" || !s.Found {
		t.Fatal(s)
	}
	put("agy", `case $1 in --version) echo 1.6.4;; models) echo "Fetching available models..."; printf 'g-neon-high\tNeon (High)\ng-neon-xhigh\tNeon (XHigh)\ng-pro\tPro\n';; esac`)
	if s := check(Antigravity()); s.Login != SignedIn || !slices.Equal(s.Models, []string{"g-neon", "g-pro"}) {
		t.Fatal(s)
	}
	put("grok", `case $1 in --version) echo "grok 1.0.116 (d45)";; models) printf 'You are logged in with grok.com.\n\nAvailable models:\n  * grok-a (default)\n  - grok-b\n';; esac`)
	if s := check(Grok()); s.Login != SignedIn || !slices.Equal(s.Models, []string{"grok-a", "grok-b"}) {
		t.Fatal(s)
	}
	// Too old on the machine; ours is used instead.
	put("opencode", "echo opencode v1.0.0")
	ours := filepath.Join(dir, "ours")
	oc := func() Executor { return All(ours)[4] }
	if s := check(oc()); !s.Found || s.Problem == "" || s.Private {
		t.Fatal(s)
	}
	put("ours", `case $1 in --version) echo opencode v9.0.0;; auth) echo "No authenticated integrations";; models) printf 'x/a\nx/deepseek-free\n';; esac`)
	if s := check(oc()); s.Problem != "" || !s.Private || s.Version != "9.0.0" || s.Free != "x/deepseek-free" || s.Login != SignedOut {
		t.Fatal(s)
	}
}
