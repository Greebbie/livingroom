// Package userpath finds the folders the user's own programs are in. An app
// opened from the Finder only gets /usr/bin:/bin:/usr/sbin:/sbin, and none of
// the agent CLIs live there.
package userpath

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Fix gives this process the PATH of the user's terminal, followed by the
// folders installers commonly use. It is called once, before anything is
// started; what we start inherits it.
func Fix() {
	home, _ := os.UserHomeDir()
	os.Setenv("PATH", join(filepath.SplitList(os.Getenv("PATH")), theirs(), common(home)))
}

// Dirs is where programs are looked for right now.
func Dirs() []string { return filepath.SplitList(os.Getenv("PATH")) }

func join(lists ...[]string) string {
	var out []string
	for _, l := range lists {
		for _, d := range l {
			if d = strings.Trim(d, `" `); filepath.IsAbs(d) && !slices.Contains(out, filepath.Clean(d)) {
				out = append(out, filepath.Clean(d))
			}
		}
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

// existing expands patterns under home and keeps the folders that are there.
// Of several versions the newest comes first.
func existing(home string, patterns ...string) (out []string) {
	for _, p := range patterns {
		if p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			if home == "" {
				continue
			}
			p = filepath.Join(home, p)
		}
		found, _ := filepath.Glob(p)
		slices.SortFunc(found, func(a, b string) int { return newer(b, a) })
		for _, d := range found {
			if st, err := os.Stat(d); err == nil && st.IsDir() {
				out = append(out, d)
			}
		}
	}
	return
}

// newer compares v9.1.0 and v22.3.0 the way people do.
func newer(a, b string) int {
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}
