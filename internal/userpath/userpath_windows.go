package userpath

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// theirs reads the PATH as it is set now. The one a program inherits is from
// when the user logged on, without what was installed since.
func theirs() (out []string) {
	for _, at := range []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Environment`},
		{registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`},
	} {
		k, err := registry.OpenKey(at.root, at.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		if v, _, err := k.GetStringValue("Path"); err == nil {
			if x, err := registry.ExpandString(v); err == nil {
				v = x
			}
			out = append(out, filepath.SplitList(v)...)
		}
		k.Close()
	}
	return
}

func common(home string) []string {
	in := func(env, rest string) string {
		if d := os.Getenv(env); d != "" {
			return filepath.Join(d, rest)
		}
		return ""
	}
	return existing(home, `.local\bin`, in("APPDATA", "npm"), in("LOCALAPPDATA", `Volta\bin`), `.bun\bin`, `scoop\shims`,
		in("LOCALAPPDATA", "pnpm"), in("LOCALAPPDATA", `Microsoft\WinGet\Links`), in("ProgramFiles", "nodejs"), `.opencode\bin`, `.cargo\bin`)
}
