package lang

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var chinese = regexp.MustCompile(`[\p{Han}，。：；（）“”《》！？、]`)

// Files whose Chinese is not for people: made up for tests, or patterns to recognise.
var notWords = regexp.MustCompile(`(_test|/mock)\.go$|/internal/(lang|acptest|faketickets)/|/internal/outbox/parse\.go:\d+:"(交付|提问|提议|说明)"|/internal/pack/clean\.go|:\d+:"\(\?im\)|:\d+:"(中文|语言 / Language)"$`)

// sentences are all Chinese string literals of the program.
func sentences(t *testing.T) map[string]string {
	root, _ := filepath.Abs("../..")
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "dist" || d.Name() == "ui") {
			return fs.SkipDir
		}
		p = filepath.ToSlash(p)
		if !strings.HasSuffix(p, ".go") || notWords.MatchString(p) {
			return nil
		}
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, p, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING && chinese.MatchString(l.Value) {
				at := p + ":" + strconv.Itoa(set.Position(l.Pos()).Line)
				if s, err := strconv.Unquote(l.Value); err == nil && !notWords.MatchString(at+":"+strings.ReplaceAll(l.Value, "`", `"`)) {
					out[s] = strings.TrimPrefix(at, root)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var verb = regexp.MustCompile(`%[-+# 0-9.]*(\[\d+\])?[a-zA-Z]`)

// verbs of a format, in the order of its arguments.
func verbs(s string) (out []string) {
	for i, v := range verb.FindAllStringSubmatch(strings.ReplaceAll(s, "%%", ""), -1) {
		n := i + 1
		if v[1] != "" {
			n, _ = strconv.Atoi(strings.Trim(v[1], "[]"))
		}
		out = append(out, strconv.Itoa(n)+v[0][len(v[0])-1:])
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func TestEverySentenceHasEnglish(t *testing.T) {
	have := sentences(t)
	for _, s := range slices.Sorted(maps.Keys(have)) {
		e, ok := en[s]
		switch {
		case !ok:
			t.Errorf("%s: no English for %q", have[s], s)
		case chinese.MatchString(strings.NewReplacer("“", "", "”", "", "’", "", "…", "", "·", "").Replace(e)):
			t.Errorf("Chinese left in %q", e)
		case strings.Contains(e, "!") && !strings.Contains(e, "<!--"):
			t.Errorf("an exclamation mark in %q", e)
		case !slices.Equal(verbs(s), verbs(e)):
			t.Errorf("%q takes other arguments than %q", e, s)
		}
	}
	for s := range en {
		if have[s] == "" && s != "、" {
			t.Errorf("nobody says %q any more", s)
		}
	}
	if out := os.Getenv("LANG_MISSING"); out != "" { // to write the next ones down
		var b strings.Builder
		for _, s := range slices.Sorted(maps.Keys(have)) {
			if _, ok := en[s]; !ok {
				b.WriteString(have[s] + "\t" + strconv.Quote(s) + "\n")
			}
		}
		os.WriteFile(out, []byte(b.String()), 0o600)
	}
}

func TestPick(t *testing.T) {
	for in, want := range map[string]string{"zh-Hans-CN": Chinese, "zh_TW.UTF-8": Chinese, "en-US": English, "de-DE": English, "": English} {
		if got := Pick(in); got != want {
			t.Error(in, got)
		}
	}
	defer Set(Chinese)
	Set(English)
	if Weekday(3) != "Wednesday" || Error("没有").Error() != "没有" || Bare("Done.") != "Done" {
		t.Fatal(Weekday(3))
	}
}

func TestCounts(t *testing.T) {
	for zh, s := range one {
		if en[zh] == "" || !slices.Equal(verbs(zh), verbs(s)) {
			t.Errorf("%q does not go with %q", s, zh)
		}
	}
	defer Set(Chinese)
	Set(English)
	const zh = "仍有 %d 位居民使用此连接。"
	if a, b := Sprintf(zh, 1), Errorf(zh, 2).Error(); a != "Still used by 1 resident." || b != "Still used by 2 residents." {
		t.Error(a, b)
	}
	Set(Chinese)
	if s := Sprintf(zh, 1); s != "仍有 1 位居民使用此连接。" {
		t.Error(s)
	}
}
