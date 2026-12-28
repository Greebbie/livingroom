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
	dirs := existing(home, `.local\bin`, in("APPDATA", "npm"), in("LOCALAPPDATA", `Volta\bin`), in("VOLTA_HOME", "bin"), `.bun\bin`, `scoop\shims`,
		in("SCOOP", "shims"), in("SCOOP_GLOBAL", "shims"), in("LOCALAPPDATA", "pnpm"), in("PNPM_HOME", ""), in("NVM_SYMLINK", ""), in("ChocolateyInstall", "bin"),
		in("LOCALAPPDATA", `Microsoft\WinGet\Links`), in("ProgramFiles", "nodejs"), `.opencode\bin`, `.cargo\bin`, `.deno\bin`,
		// Where the installers of Codex, Antigravity and Grok put them.
		in("LOCALAPPDATA", `Programs\OpenAI\Codex\bin`), in("LOCALAPPDATA", `agy\bin`), `.grok\bin`)
	return append(dirs, registered{appPaths, codexRegistered()}.dirs()...)
}

// appPaths is where installers register a program without touching PATH.
func appPaths(program string) (out []string) {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		k, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\App Paths\`+program, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		if v, _, err := k.GetStringValue(""); err == nil {
			if x, err := registry.ExpandString(v); err == nil {
				v = x
			}
			out = append(out, v)
		}
		k.Close()
	}
	return
}

// codexRegistered lists the user's Codex packages from the Store. The folder they
// are in, WindowsApps, cannot be listed without being an administrator.
func codexRegistered() map[string]string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	out := map[string]string{}
	for _, name := range names {
		if codexVersion(name) == nil {
			continue
		}
		p, err := registry.OpenKey(k, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		if root, _, err := p.GetStringValue("PackageRootFolder"); err == nil {
			out[name] = root
		}
		p.Close()
	}
	return out
}
