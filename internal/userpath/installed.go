package userpath

import (
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// What Windows knows about installed programs that are not on PATH. The registry
// is read in userpath_windows.go; what to make of it is decided here, so that it
// can be tested anywhere.
type registered struct {
	appPaths func(program string) []string // App Paths, by the name of the file
	packages map[string]string             // Store packages of this user: full name -> folder
}

// programs are the CLIs that may be in App Paths.
var programs = []string{"claude", "codex", "agy", "grok", "opencode", "gemini"}

// dirs are the folders to add to PATH.
func (r registered) dirs() (out []string) {
	for _, p := range programs {
		for _, path := range r.appPaths(p + ".exe") {
			path = strings.Trim(path, `" `)
			// A desktop app can have the same name as the CLI. Asked for its version, it would open.
			if filepath.IsAbs(path) && strings.EqualFold(filepath.Base(path), p+".exe") && console(path) && !isFile(filepath.Join(filepath.Dir(path), "resources", p+".exe")) {
				out = append(out, filepath.Dir(path))
			}
		}
	}
	return append(out, codexPackages(r.packages)...)
}

// codexPackages finds the CLI inside the Codex app from the Microsoft Store, the
// newest first. It is app\resources\codex.exe; app\Codex.exe is the desktop app.
func codexPackages(packages map[string]string) (out []string) {
	type found struct {
		version []int
		dir     string
	}
	var all []found
	for name, root := range packages {
		v := codexVersion(name)
		dir := filepath.Join(root, "app", "resources")
		if v == nil || !filepath.IsAbs(root) || !strings.EqualFold(filepath.Base(filepath.Clean(root)), name) || !console(filepath.Join(dir, "codex.exe")) {
			continue
		}
		all = append(all, found{v, dir})
	}
	slices.SortFunc(all, func(a, b found) int { return slices.Compare(b.version, a.version) })
	for _, f := range all {
		out = append(out, f.dir)
	}
	return
}

// codexVersion reads the full name of a package, Name_Version_Architecture_Resource_Publisher.
// It is nil unless the package is OpenAI's Codex: the last part comes from the
// certificate the Store checked.
func codexVersion(name string) []int {
	part := strings.Split(name, "_")
	if len(part) != 5 || !strings.EqualFold(part[0], "OpenAI.Codex") || part[3] != "" || !strings.EqualFold(part[4], "2p2nqsd0c76g0") {
		return nil
	}
	n := strings.Split(part[1], ".")
	if len(n) != 4 {
		return nil
	}
	v := make([]int, 4)
	for i, s := range n {
		x, err := strconv.ParseUint(s, 10, 16)
		if err != nil {
			return nil
		}
		v[i] = int(x)
	}
	return v
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

// console says whether a Windows program is one for the console, as its header does.
func console(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	at := func(off int64, n int) []byte {
		b := make([]byte, n)
		if _, err := io.ReadFull(io.NewSectionReader(f, off, int64(n)), b); err != nil {
			return make([]byte, n)
		}
		return b
	}
	if string(at(0, 2)) != "MZ" {
		return false
	}
	pe := int64(binary.LittleEndian.Uint32(at(0x3c, 4)))
	// The signature, 20 bytes of file header, and 68 bytes into the optional one.
	return string(at(pe, 4)) == "PE\x00\x00" && binary.LittleEndian.Uint16(at(pe+24+68, 2)) == 3
}
