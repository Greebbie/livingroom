package lang

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
)

// System is the language the computer is set to, for Pick. LIVINGROOM_LANG
// stands in for it, for scripts and tests.
func System() string {
	if s := os.Getenv("LIVINGROOM_LANG"); s != "" {
		return s
	}
	return system()
}

func fromEnv() string {
	return cmp.Or(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"))
}

// The choice is kept in the data directory. "" follows the computer.
func file(home string) string { return filepath.Join(home, "settings.json") }

func Choice(home string) string {
	var v struct {
		Language string `json:"language"`
	}
	b, err := os.ReadFile(file(home))
	if err != nil || json.Unmarshal(b, &v) != nil || !Known(v.Language) {
		return ""
	}
	return v.Language
}

// Choose keeps the choice; it does not switch over.
func Choose(home, choice string) error {
	b, _ := json.Marshal(map[string]string{"language": choice})
	tmp := file(home) + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file(home))
}

// Use switches to what was chosen, or else to the language of the computer.
func Use(home, system string) { Set(cmp.Or(Choice(home), Pick(system))) }
