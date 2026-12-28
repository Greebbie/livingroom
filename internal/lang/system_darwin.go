package lang

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// The terminal's LANG says nothing about the system, and an app has none.
func system() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return fromEnv()
	}
	return first(string(out))
}

// first of a list such as `(\n    "zh-Hans-CN",\n    en\n)`.
func first(list string) string {
	f := strings.FieldsFunc(list, func(r rune) bool { return strings.ContainsRune("(), \"\n\t", r) })
	if len(f) == 0 {
		return ""
	}
	return f[0]
}
