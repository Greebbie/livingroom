//go:build !windows

package userpath

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// home is a user whose shell is a script.
func home(t *testing.T, shell string) string {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin") // what the Finder gives
	sh := filepath.Join(h, "shell")
	if err := os.WriteFile(sh, []byte("#!/bin/sh\n"+shell), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", sh)
	return h
}

func TestFix(t *testing.T) {
	h := home(t, `echo "Welcome back"; PATH="$HOME/odd place:/usr/bin:relative" /bin/sh -c "$2"; echo bye`+"\n")
	for _, d := range []string{".local/bin", ".nvm/versions/node/v9.1.0/bin", ".nvm/versions/node/v22.3.0/bin"} {
		os.MkdirAll(filepath.Join(h, d), 0o755)
	}
	Fix()
	got := Dirs()
	want := []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin", h + "/odd place", h + "/.local/bin"}
	if !slices.Equal(got[:len(want)], want) || slices.Contains(got, "relative") || slices.Contains(got, h+"/.bun/bin") {
		t.Fatal(got)
	}
	if slices.Index(got, h+"/.nvm/versions/node/v22.3.0/bin") > slices.Index(got, h+"/.nvm/versions/node/v9.1.0/bin") {
		t.Fatal("the older node comes first", got)
	}
}

// A shell that hangs or fails costs a moment, not the usual places.
func TestFixWithABadShell(t *testing.T) {
	defer func(d time.Duration) { wait = d }(wait)
	wait = 200 * time.Millisecond
	for _, sh := range []string{"sleep 60\n", "exit 3\n"} {
		h := home(t, sh)
		os.MkdirAll(filepath.Join(h, ".local/bin"), 0o755)
		at := time.Now()
		Fix()
		if time.Since(at) > 3*time.Second || !strings.Contains(os.Getenv("PATH"), h+"/.local/bin") {
			t.Fatal(sh, time.Since(at), os.Getenv("PATH"))
		}
	}
}
