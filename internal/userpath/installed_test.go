package userpath

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const (
	desktopApp = 2
	consoleApp = 3
)

// program writes the header of a Windows program and nothing else.
func program(t *testing.T, kind uint16, path ...string) string {
	b := make([]byte, 0x80+24+70)
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[0x3c:], 0x80)
	copy(b[0x80:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(b[0x80+24+68:], kind)
	p := filepath.Join(path...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCodexFromTheStore(t *testing.T) {
	apps := filepath.Join(t.TempDir(), "程序 文件", "WindowsApps")
	packages := map[string]string{}
	add := func(name string, cli bool) string {
		root := filepath.Join(apps, name)
		program(t, desktopApp, root, "app", "Codex.exe")
		if cli {
			program(t, consoleApp, root, "app", "resources", "codex.exe")
		}
		packages[name] = root
		return filepath.Join(root, "app", "resources")
	}
	old := add("OpenAI.Codex_26.99.1.0_x64__2p2nqsd0c76g0", true)
	newest := add("OpenAI.Codex_26.1218.6710.0_x64__2p2nqsd0c76g0", true) // by number, not by letter
	add("OpenAI.Codex_27.0.0.0_x64__2p2nqsd0c76g0", false)                // only the desktop app
	for _, other := range []string{
		"OpenAI.Codex_99.0.0.0_x64__aaaaaaaaaaaaa",       // another publisher
		"OpenAI.CodexTools_99.0.0.0_x64__2p2nqsd0c76g0",  // another app
		"OpenAI.Codex_99.0.0_x64__2p2nqsd0c76g0",         // no version
		"OpenAI.Codex_x_99.0.0.0_x64__2p2nqsd0c76g0",     // not a full name
		"OpenAI.Codex_99.0.0.0_x64_extra_2p2nqsd0c76g0",  // resources only
		"OpenAI.Codex_99.0.0.-1_x64__2p2nqsd0c76g0", "x", // nonsense
	} {
		add(other, true)
	}
	packages["OpenAI.Codex_98.0.0.0_x64__2p2nqsd0c76g0"] = filepath.Join(apps, "x") // a folder that is another package's
	packages["OpenAI.Codex_97.0.0.0_x64__2p2nqsd0c76g0"] = filepath.Join(apps, "OpenAI.Codex_97.0.0.0_x64__2p2nqsd0c76g0")
	packages["OpenAI.Codex_96.0.0.0_x64__2p2nqsd0c76g0"] = "OpenAI.Codex_96.0.0.0_x64__2p2nqsd0c76g0"
	if got := codexPackages(packages); !slices.Equal(got, []string{newest, old}) {
		t.Fatal(got)
	}
}

func TestAppPaths(t *testing.T) {
	dir := t.TempDir()
	good := program(t, consoleApp, dir, "Program Files", "工具", "grok.exe")
	stub := program(t, consoleApp, dir, "app", "Codex.exe")
	program(t, consoleApp, dir, "app", "resources", "codex.exe")
	text := filepath.Join(dir, "gemini.exe")
	os.WriteFile(text, []byte("not a program"), 0o755)
	r := registered{appPaths: func(p string) []string {
		return map[string][]string{
			"grok.exe":     {`"` + good + `"`},
			"codex.exe":    {stub},                                                 // the desktop app has the CLI below it
			"claude.exe":   {program(t, desktopApp, dir, "desktop", "claude.exe")}, // same name, but it opens a window
			"agy.exe":      {program(t, consoleApp, dir, "bin", "agy-desktop-helper.exe"), program(t, consoleApp, dir, "bin", "language_server.exe")},
			"gemini.exe":   {text, filepath.Join(dir, "gone", "gemini.exe")},
			"opencode.exe": {"opencode.exe", good + " --flag"},
		}[p]
	}}
	if got := r.dirs(); !slices.Equal(got, []string{filepath.Dir(good)}) {
		t.Fatal(got)
	}
}

// Looking again starts from the PATH the app was given. What an earlier look had
// added does not stay in front of a newer version.
func TestLookingAgainForgetsWhatWasAdded(t *testing.T) {
	dir := t.TempDir()
	at := func(n string) string { d := filepath.Join(dir, n); os.MkdirAll(d, 0o755); return d }
	own, v1, v2 := at("own"), at("v1"), at("v2")
	t.Setenv("PATH", own)
	defer func(l []string) { inherited = l }(inherited)
	inherited = Dirs()
	set([]string{v1})
	set([]string{v2, v1})
	if got := Dirs(); !slices.Equal(got, []string{own, v2, v1}) {
		t.Fatal(got)
	}
}

func TestStoreRejectsWindowedProgram(t *testing.T) {
	const name = "OpenAI.Codex_26.99.1.0_x64__2p2nqsd0c76g0"
	root := filepath.Join(t.TempDir(), name)
	program(t, desktopApp, root, "app", "resources", "codex.exe")
	if dirs := codexPackages(map[string]string{name: root}); len(dirs) != 0 {
		t.Fatal(dirs)
	}
}

func TestPathEntryCannotSplit(t *testing.T) {
	if path := join([]string{t.TempDir() + string(filepath.ListSeparator) + "relative"}); path != "" {
		t.Fatal(path)
	}
}
