package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Greebbie/livingroom/internal/host"
)

func TestSignInCommands(t *testing.T) {
	for name, want := range map[string]string{"claude": "claude auth login", "codex": "codex login", "opencode": "opencode auth login", "antigravity": "agy login", "grok": "grok login", "gemini": "gemini"} {
		if got := strings.Join(host.SignIn(name), " "); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	for _, bad := range []string{"", "sh", "codex; rm -rf ~", "codex login"} {
		if len(host.SignIn(bad)) != 0 || (&shell{}).signIn(bad) == nil {
			t.Errorf("%q must open nothing", bad)
		}
	}
	if got := consoleLine(`C:\Users\An Li\npm\codex.cmd`, []string{"login"}); got != `cmd.exe /k ""C:\Users\An Li\npm\codex.cmd" login"` {
		t.Error(got)
	}
}

// The script runs here without a Terminal around it: the right program, with its
// arguments and the PATH, from a folder with a quote and a space in its name.
func TestSignInScriptRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}
	dir := filepath.Join(t.TempDir(), "it's here")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "codex")
	os.WriteFile(bin, []byte("#!/bin/sh\necho \"asked: $# $1 $2\"\necho \"$PATH\"\n"), 0o700)
	t.Setenv("TMPDIR", dir)
	script, err := writeScript(signInScript(bin, []string{"auth", "login"}, dir+":/usr/bin:/bin"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script)
	cmd.Env = append(os.Environ(), "TERM=dumb")
	out, err := cmd.Output()
	if err != nil || !strings.Contains(string(out), "asked: 2 auth login\n"+dir+":/usr/bin:/bin\n") || !strings.Contains(string(out), "LivingRoom") {
		t.Fatalf("%v %s", err, out)
	}
	if _, err := os.Stat(script); !os.IsNotExist(err) {
		t.Fatal("the script is still there")
	}
}
