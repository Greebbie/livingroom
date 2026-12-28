package packs

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/operation"
	"github.com/Greebbie/livingroom/internal/outbox"
	"github.com/Greebbie/livingroom/internal/pack"
)

var fence = regexp.MustCompile("(?ms)^```(?:json|md) (\\S+\\.(?:json|md))([^\n]*)\n(.*?)^```$")

// Whoever copies the examples of docs/MAKING-A-RESIDENT.md gets a resident that works.
func TestTheGuide(t *testing.T) {
	for _, doc := range []string{"MAKING-A-RESIDENT.md", "MAKING-A-RESIDENT.zh-CN.md"} {
		b, err := os.ReadFile("../docs/" + doc)
		if err != nil {
			t.Fatal(err)
		}
		files, handed, second := map[string][]byte{}, []outbox.Item{}, 0
		for _, m := range fence.FindAllStringSubmatch(string(b), -1) {
			name, body := m[1], []byte(m[3])
			switch {
			case strings.HasPrefix(name, "outbox/"):
				items, err := outbox.Parse(body)
				if err != nil || len(items) != 1 {
					t.Fatal(doc, name, err)
				}
				// Parse forgives other names for a field; a guide must have the real ones.
				d := json.NewDecoder(strings.NewReader(m[3]))
				d.DisallowUnknownFields()
				if err := d.Decode(&outbox.Item{}); err != nil {
					t.Error(doc, name, err)
				}
				handed = append(handed, items[0])
			case m[2] != "": // the second resident's
				as, err := pack.ParseAutomations(body)
				if err != nil || len(as) != 1 || !strings.HasPrefix(as[0].On.Folder, "~/Documents/LivingRoom/") {
					t.Error(doc, name, as, err)
				}
				second++
			default:
				files[name] = body
			}
		}
		h, left, scrubbed, err := pack.ParseHome(files)
		if err != nil || len(left)+scrubbed > 0 {
			t.Fatal(doc, err, left, scrubbed)
		}
		if len(files) != 5 || second != 1 || len(h.Automations) != 2 || len(h.Actions) != 1 || len(h.Manifest.Blanks) != 2 || len(pack.Skills(h.Files)) != 1 {
			t.Errorf("%s: %d files, %+v", doc, len(files), h)
		}
		if pack.SoulName(string(h.Files["SOUL.md"])) != h.Manifest.Name || pack.Purpose(string(h.Files["SOUL.md"])) == "" {
			t.Error(doc, "SOUL.md", h.Manifest.Name)
		}
		var kinds []string
		for _, x := range handed {
			kinds = append(kinds, x.Type)
			if x.Type == "propose" {
				if _, err := operation.Build(&h.Actions[0], x.Content, map[string]string{"conn.base": "http://127.0.0.1"}, time.Now()); err != nil || x.Action != h.Actions[0].Name {
					t.Error(doc, x.Action, err)
				}
			}
		}
		if !slices.Equal(kinds, []string{"delivery", "ask", "propose", "note"}) {
			t.Error(doc, kinds)
		}
	}
}
