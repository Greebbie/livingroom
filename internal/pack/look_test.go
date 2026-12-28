package pack

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestHousehold(t *testing.T) {
	for home := range 40 {
		var house []Appearance
		used, coats := map[string]int{}, map[string]bool{}
		for i := range MaxHousehold() {
			id := fmt.Sprintf("r_%d_%d", home, i)
			a := Look(id, 0, house)
			if err := a.check(); err != nil {
				t.Fatal(a, err)
			}
			if a != Look(id, 0, house) {
				t.Fatal("not the same one twice")
			}
			if !Fits(a, house) || coats[a.Species+a.Coat] {
				t.Fatalf("%d: %+v is here already", i, a)
			}
			if i < 2*len(kinds) && used[a.Species] != i/len(kinds) {
				t.Fatalf("%d: %s again before everybody had a turn", i, a.Species)
			}
			used[a.Species]++
			coats[a.Species+a.Coat] = true
			house = append(house, a)
		}
	}
	if MaxHousehold() < 24 {
		t.Fatal(MaxHousehold())
	}
}

func TestFits(t *testing.T) {
	bear := Appearance{Species: "bear", Coat: "cream"}
	brown := Appearance{Species: "bear", Coat: "brown"}
	if !Fits(bear, nil) || Fits(bear, []Appearance{bear}) || Fits(brown, []Appearance{bear}) {
		t.Fatal("a second bear has to wait for the other species")
	}
}

// The page draws from its own table of the same species.
func TestSpeciesMatchThePage(t *testing.T) {
	b, err := os.ReadFile("../../ui/js/animals.js")
	if err != nil {
		t.Fatal(err)
	}
	hats := map[string]string{"ALLHAT": anyHat, "SMALL": smallHat, "TINY": tinyHat}
	rows := regexp.MustCompile(`(?m)^  (\w+):\s+\{ coats: '([^']+)',\s*wears: (?:'([^']+)'|NECK),\s*hats: (?:'([^']+)'|(\w+))`).FindAllStringSubmatch(string(b), -1)
	if len(rows) != len(kinds) {
		t.Fatalf("%d species on the page, %d here", len(rows), len(kinds))
	}
	for i, m := range rows {
		wears, hat := m[3], m[4]
		if wears == "" {
			wears = anyWear
		}
		if hat == "" {
			hat = hats[m[5]]
		}
		k := kinds[i]
		if got, want := []string{m[1], m[2], wears, hat}, []string{k.name, strings.Join(k.coats, " "), strings.Join(k.wears, " "), strings.Join(k.hats, " ")}; strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("page %q\nhere %q", got, want)
		}
	}
}
