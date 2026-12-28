package packs

import (
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/Greebbie/livingroom/internal/pack"
)

// The sample packs must load, lose nothing on the way in and leave the choice of
// executor to the machine they arrive on.
func TestSamplePacks(t *testing.T) {
	for _, dir := range []string{"zh/scout", "zh/penny", "en/scout", "en/penny"} {
		name := path.Base(dir)
		files, skipped, err := pack.ReadDir(dir, nil)
		if err != nil {
			t.Fatal(name, err)
		}
		for f, b := range files {
			if strings.ContainsAny(string(b), "！!") {
				t.Errorf("%s/%s: exclamation mark", dir, f)
			}
			if strings.HasPrefix(dir, "en/") && regexp.MustCompile(`[\p{Han}，。：、]`).Match(b) {
				t.Errorf("%s/%s: Chinese in the English pack", dir, f)
			}
		}
		h, left, scrubbed, err := pack.ParseHome(files)
		if err != nil || len(skipped)+len(left)+scrubbed > 0 {
			t.Fatal(name, err, skipped, left, scrubbed)
		}
		if m := h.Manifest; m.Agent+m.Model+m.Effort != "" {
			t.Error(name, "asks for an executor")
		}
		if h.Manifest.ID != name || pack.SoulName(string(h.Files["SOUL.md"])) != h.Manifest.Name || pack.Purpose(string(h.Files["SOUL.md"])) == "" {
			t.Error(name, h.Manifest)
		}
		for _, a := range h.Automations {
			if a.ID == "" || a.Enabled {
				t.Errorf("%s: %s has no id, or is on", name, a.Name)
			}
		}
		skills := pack.Skills(h.Files)
		if len(skills) == 0 {
			t.Error(name, "has no skill")
		}
		for _, s := range skills {
			m, _ := pack.FrontMatter(string(h.Files["skills/"+s.Name+"/SKILL.md"]))
			if pack.Text(m, "name") != s.Name || pack.Text(m, "description") == "" {
				t.Error(name, s)
			}
		}
	}
}

// Both languages have the same habits, actions and blanks, by the same names.
func TestTheSameInBothLanguages(t *testing.T) {
	for _, name := range Names {
		shape := func(dir string) string {
			files, _, err := pack.ReadDir(dir, nil)
			if err != nil {
				t.Fatal(err)
			}
			h, _, _, err := pack.ParseHome(files)
			if err != nil {
				t.Fatal(err)
			}
			s := ""
			for _, a := range h.Automations {
				s += a.ID + a.Cron + a.Missed
			}
			for _, b := range h.Manifest.Blanks {
				s += b.Key
			}
			for _, k := range pack.Skills(h.Files) {
				s += k.Name
			}
			for _, a := range h.Actions {
				s += a.Name
				for _, f := range a.Preview {
					s += f
				}
			}
			return s
		}
		if zh, en := shape("zh/"+name), shape("en/"+name); zh != en {
			t.Errorf("%s: %s\n%s", name, zh, en)
		}
	}
}
