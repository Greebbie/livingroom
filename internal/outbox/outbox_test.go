package outbox

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestButtons(t *testing.T) {
	for in, want := range map[string][]Button{
		`["展开讲"," ","少写一点"]`:                                                                 {{Key: "b1", Label: "展开讲"}, {Key: "b2", Label: "少写一点"}},
		`[{"key":"open","label":"看全文","open":true},"展开讲"]`:                                   {{Key: "open", Label: "看全文", Open: true}, {Key: "b2", Label: "展开讲"}},
		`[{"key":"../x","label":"一"},{"key":"b1","label":"二"},{"key":"b1","label":"三"},"四"]`: {{Key: "b2", Label: "一"}, {Key: "b1", Label: "二"}, {Key: "b3", Label: "三"}},
	} {
		i := Item{Type: "delivery", Title: "t", File: "f"}
		if err := json.Unmarshal([]byte(in), &i.Buttons); err != nil {
			t.Fatal(in, err)
		}
		if err := i.check(); err != nil || !reflect.DeepEqual(i.Buttons, want) {
			t.Errorf("%s\n got  %v %v\n want %v", in, i.Buttons, err, want)
		}
	}
}

// Every example in the instructions is a file the host takes as it is, and so
// are the harmless ways to get one wrong.
func TestParse(t *testing.T) {
	kinds := ""
	for _, l := range strings.Split(Help, "\n") {
		if !strings.HasPrefix(l, "{") {
			continue
		}
		if !json.Valid([]byte(l)) {
			t.Error("not JSON:", l)
		}
		is, err := Parse([]byte(l))
		if err != nil || len(is) != 1 || is[0].check() != nil {
			t.Fatal(l, is, err)
		}
		kinds += is[0].Type + " "
	}
	if kinds != "delivery ask propose note " {
		t.Fatal(kinds)
	}
	for in, want := range map[string]string{
		"```json\n{\"type\":\"note\",\"text\":\"好\"}\n```\n写好了":            "note:好",
		"\xef\xbb\xbf{\"type\":\"note\",\"text\":\"一\n二\",}":               "note:一\n二",
		`{"type":"message","content":"好"}`:                                 "note:好",
		`{"note":{"text":"好"}}`:                                            "note:好",
		`[{"type":"note","text":"一"},{"type":"note","text":"二"}]`:          "note:一 note:二",
		`{"type":"note","text":"一"}` + "\n" + `{"type":"note","text":"二"}`: "note:一 note:二",
		`{"type":"deliver","title":"t","path":"a.md","description":"说"}`:   "delivery:a.md",
		`{"question":"谁","options":[{"label":"甲"},{"label":"乙"}]}`:         "ask:甲,乙",
		`{"type":"proposal","action":"x","fields":{"a":1}}`:                "propose:x1",
		`{"type":"note","text":"他说\"好\""}`:                                 `note:他说"好"`,
	} {
		is, err := Parse([]byte(in))
		var got []string
		for _, i := range is {
			if e := i.check(); e != nil {
				err = e
			}
			got = append(got, i.Type+":"+map[string]string{"note": i.Text, "delivery": i.File, "ask": strings.Join(i.Options, ","), "propose": i.Action + string(i.Content["a"])}[i.Type])
		}
		if s := strings.Join(got, " "); err != nil || s != want {
			t.Errorf("%s\n got  %q %v\n want %q", in, s, err, want)
		}
	}
	for _, in := range []string{`{"type":"note","text":"一`, `{"type":"note","text":"一"}{"type":"no`, `好`, `[]`, `{"type":"note","text":["a"]}`, `3`, ``} {
		if is, err := Parse([]byte(in)); err == nil {
			t.Error("took", in, is)
		}
	}
	for _, in := range []string{`{"type":"party"}`, `{"type":"ask"}`, `{}`} {
		if is, err := Parse([]byte(in)); err == nil && is[0].check() == nil {
			t.Error("took", in)
		}
	}
}
