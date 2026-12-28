package host_test

import (
	"os"
	"strings"
	"testing"

	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/lang"
)

func TestLanguageIsSwitchedOnTheSpot(t *testing.T) {
	defer lang.Set(lang.Chinese)
	w := newWorld(t, clock.Real{})
	if s := w.do("GET", "/api/settings", nil); s["language"] != "" || s["in_use"] != "zh" || s["home"] != w.home {
		t.Fatal(s)
	}
	from := M{"source": "sample", "id": "penny"}
	sample := func() M { return w.do("POST", "/api/previews", from) }
	r := w.moveIn(from, nil)
	if code, _ := w.try("PATCH", "/api/settings", M{"language": "fr"}); code != 400 {
		t.Fatal(code)
	}
	w.do("PATCH", "/api/settings", M{"language": "en"})
	if s := w.do("GET", "/api/state", nil); s["language"] != "en" || get(s, "residents", 0, "name") != "小秘" {
		t.Fatal(s)
	}
	if p := sample(); p["name"] != "Penny" || get(p, "rows", 0, "what") != "Persona" {
		t.Fatal(p)
	}
	if _, e := w.try("GET", "/api/residents/r_none", nil); str(e, "error", "message") != "Could not find this resident." {
		t.Fatal(e)
	}
	// The next run gets its instructions in the language in use.
	w.do("POST", "/api/residents/"+r+"/chat", M{"text": "hello"})
	eventually(t, "instructions", func() bool { return strings.Contains(w.read(r, "AGENTS.md"), "in English") })
	w.idle(r)
	w.restart()
	if s := w.do("GET", "/api/settings", nil); s["language"] != "en" || s["in_use"] != "en" {
		t.Fatal(s)
	}
	w.do("PATCH", "/api/settings", M{"language": ""})
	if s := w.do("GET", "/api/state", nil); s["language"] != "zh" {
		t.Fatal(s)
	}
	os.WriteFile(w.home+"/settings.json", []byte("{"), 0o600)
	w.restart() // a broken file is no reason not to start
}
