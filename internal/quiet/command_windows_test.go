package quiet

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// With the variable set, the test program is what an npm wrapper starts: it says
// which arguments it got.
func TestMain(m *testing.M) {
	if os.Getenv("LIVINGROOM_ECHO") != "" {
		json.NewEncoder(os.Stdout).Encode(os.Args[1:])
		return
	}
	os.Exit(m.Run())
}

// The rules of batchLine against the real cmd.exe.
func TestCommandStartsABatchFile(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "An Li & 小研")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "tool.cmd")
	os.WriteFile(script, []byte("@ECHO off\r\n\"%LIVINGROOM_ECHO%\" %*\r\n"), 0o700)
	t.Setenv("LIVINGROOM_ECHO", self)
	args := []string{"app-server", "", `a"b`, `" & echo broken & "`, `%PATH%`, `100%`, `a|b>c<d^e`, `!x!`, `C:\dir\`, `\"`, `x\\"y`, "two words", `args=["-y","http://h/?a=1&b=%20"]`}
	cmd, err := Command(t.Context(), script, args...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.Output()
	var got []string
	if err != nil || json.Unmarshal(out, &got) != nil || !slices.Equal(got, args) {
		t.Fatalf("%v\n%s\n%q", err, out, args)
	}
}
