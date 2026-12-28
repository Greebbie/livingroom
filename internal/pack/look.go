package pack

import (
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/Greebbie/livingroom/internal/lang"
)

// Appearance is what the room draws a resident from (ui/js/animals.js). An
// empty Accessory, Hat or Held means none.
type Appearance struct {
	Species   string `json:"species"`
	Coat      string `json:"coat"`
	Pattern   string `json:"pattern"`
	Accessory string `json:"accessory"`
	Hat       string `json:"hat"`
	Held      string `json:"held"`
	Seed      int    `json:"seed"` // the small quirks: colours of the things worn, ears, build, the wobble of the line
}

// kind is what a species can look like. The page has the same table with the
// drawing in it; TestSpeciesMatchThePage compares the two.
type kind struct {
	name               string
	coats, wears, hats []string
}

func species(name, coats, wears, hats string) kind {
	return kind{name, strings.Fields(coats), strings.Fields(wears), strings.Fields(hats)}
}

const (
	anyHat    = "beret beanie leaf flower cap straw"
	smallHat  = "leaf flower beret"
	tinyHat   = "leaf flower"
	anyWear   = "scarf bandana glasses tie badge satchel bow"
	maxSeed   = 1 << 20
	noPattern = "plain"
)

var (
	kinds = []kind{
		species("cat", "gray ochre cream tan brown", anyWear, smallHat),
		species("fox", "ochre tan brown gray", "scarf bandana glasses tie satchel bow", smallHat),
		species("bear", "umber brown cream gray", anyWear, anyHat),
		species("rabbit", "cream peach gray tan", anyWear, tinyHat),
		species("owl", "brown gray plum tan", "scarf bandana tie badge satchel bow", anyHat),
		species("deer", "tan brown ochre", "scarf bandana tie badge satchel bow", tinyHat),
		species("hedgehog", "umber gray brown", "glasses bow", "leaf flower beanie"),
		species("frog", "sage ochre moss", "scarf bandana tie badge satchel bow", anyHat),
		species("penguin", "slate blue gray", anyWear, anyHat),
		species("duck", "cream yellow tan sage", anyWear, anyHat),
		species("mouse", "gray tan cream brown", anyWear, smallHat),
		species("sheep", "cream gray tan", "scarf bandana glasses tie badge bow", anyHat),
		species("squirrel", "brown ochre gray umber", anyWear, smallHat),
		species("koala", "gray tan brown", anyWear, anyHat),
		species("turtle", "sage moss ochre", "scarf bandana glasses tie bow", anyHat),
		species("seal", "gray cream slate tan", "scarf bandana glasses tie badge bow", anyHat),
		species("elephant", "gray slate tan", "scarf bandana satchel", anyHat),
		species("panda", "black umber slate", "scarf bandana tie badge satchel bow", anyHat),
	}
	patterns = []string{noPattern, "patch", "blaze", "freckles"}
	things   = []string{"mug", "book", "plant", "pencils"}
)

func (a Appearance) check() error {
	i := slices.IndexFunc(kinds, func(k kind) bool { return k.name == a.Species })
	if i < 0 {
		return lang.Errorf("appearance.species 不能为 %q", a.Species)
	}
	k := kinds[i]
	for _, f := range []struct {
		key, value string
		values     []string
		empty      bool
	}{{"coat", a.Coat, k.coats, false}, {"pattern", a.Pattern, patterns, false}, {"accessory", a.Accessory, k.wears, true},
		{"hat", a.Hat, k.hats, true}, {"held", a.Held, things, true}} {
		if !slices.Contains(f.values, f.value) && !(f.empty && f.value == "") {
			return lang.Errorf("appearance.%s 不能为 %q", f.key, f.value)
		}
	}
	if a.Seed < 0 || a.Seed >= maxSeed {
		return lang.Errorf("appearance.seed 必须在 0 到 %d 之间", maxSeed-1)
	}
	return nil
}

// choices are the species, with their free coats, that the next resident of
// this household may have: no species in the same coat twice, and no species
// again before every other has had its turn.
func choices(house []Appearance) []kind {
	used, taken := map[string]int{}, map[[2]string]bool{}
	for _, a := range house {
		used[a.Species]++
		taken[[2]string{a.Species, a.Coat}] = true
	}
	var out []kind
	fewest := len(house) + 1
	for _, k := range kinds {
		k.coats = slices.DeleteFunc(slices.Clone(k.coats), func(c string) bool { return taken[[2]string{k.name, c}] })
		if len(k.coats) == 0 || used[k.name] > fewest {
			continue
		}
		if used[k.name] < fewest {
			fewest, out = used[k.name], nil
		}
		out = append(out, k)
	}
	return out
}

// Fits reports whether somebody who looks like a may join the household.
func Fits(a Appearance, house []Appearance) bool {
	return slices.ContainsFunc(choices(house), func(k kind) bool { return k.name == a.Species && slices.Contains(k.coats, a.Coat) })
}

// Look deals an appearance that fits the household. The same id, turn and
// household always give the same one.
func Look(id string, turn int, house []Appearance) Appearance {
	r := rand.New(rand.NewChaCha8(sha256.Sum256(fmt.Appendf(nil, "%s|%d", id, turn))))
	pick := func(l []string) string { return l[r.IntN(len(l))] }
	from := choices(house)
	if len(from) == 0 { // every coat of every species lives here already; see MaxHousehold
		from = kinds
	}
	k := from[r.IntN(len(from))]
	// The two who sit next to the newcomer have another colour, if that is possible.
	coats := slices.DeleteFunc(slices.Clone(k.coats), func(c string) bool {
		return slices.ContainsFunc(house[max(0, len(house)-2):], func(n Appearance) bool { return n.Coat == c })
	})
	if len(coats) == 0 {
		coats = k.coats
	}
	a := Appearance{Species: k.name, Coat: pick(coats), Pattern: noPattern, Seed: r.IntN(maxSeed)}
	if r.IntN(10) < 6 {
		a.Pattern = pick(patterns[1:])
	}
	if r.IntN(10) < 8 {
		a.Accessory = pick(k.wears)
	}
	if n := r.IntN(100); n < 28 || (a.Accessory == "" && n < 60) {
		a.Hat = pick(k.hats)
	}
	// Three things on one small animal are too many.
	if n := r.IntN(100); n < 28 && (a.Hat == "" || a.Accessory == "") {
		a.Held = pick(things)
	}
	return a
}

// MaxHousehold is how many can live together before two have to look alike.
func MaxHousehold() (n int) {
	for _, k := range kinds {
		n += len(k.coats)
	}
	return n
}
