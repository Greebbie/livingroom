package lang

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	han      = regexp.MustCompile(`[\p{Han}，。：；（）、]`)
	entry    = regexp.MustCompile(`(?m)^  '((?:[^'\\]|\\.)*)': (.*),$`)
	constant = regexp.MustCompile(`(?m)^const (RUN|KIND|SOURCES|GROUPS|STEPS|NOTICES|PRICE|WEEK|EFFORT) = .*;$`)
	quoted   = regexp.MustCompile(`'([^']*)'`)
	comment  = regexp.MustCompile(`(?m)(^|\s)//.*$`)
	regex    = regexp.MustCompile(`/(?:[^/\n\\\[]|\\.|\[(?:[^\]\n\\]|\\.)*\])+/[a-z]*(?:[.),;]|\s*:)`)
)

// words finds what the page says: t`…` with {} for each value, and the constants
// that are put into words where they are used. rest is what is left of the source.
func words(src string) (found []string, rest string) {
	src = constant.ReplaceAllStringFunc(src, func(c string) string {
		for _, m := range quoted.FindAllStringSubmatch(c, -1) {
			if han.MatchString(m[1]) {
				found = append(found, m[1])
			}
		}
		return ""
	})
	var out strings.Builder
	for i := 0; i < len(src); {
		if !strings.HasPrefix(src[i:], "t`") || i > 0 && regexp.MustCompile(`[\w.$]`).MatchString(src[i-1:i]) {
			out.WriteByte(src[i])
			i++
			continue
		}
		key, j := "", i+2
		for src[j] != '`' {
			if !strings.HasPrefix(src[j:], "${") {
				key += src[j : j+1]
				j++
				continue
			}
			from, depth := j+2, 1
			for j += 2; depth > 0; j++ {
				switch src[j] {
				case '{':
					depth++
				case '}':
					depth--
				}
			}
			more, left := words(src[from : j-1])
			found = append(found, more...)
			out.WriteString(left)
			key += "{}"
		}
		found, i = append(found, key), j+1
	}
	return found, out.String()
}

func TestThePageSpeaksEnglish(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("../../ui/js", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	table, used := map[string]string{}, map[string]bool{}
	for _, m := range entry.FindAllStringSubmatch(read("en.js"), -1) {
		if table[m[1]] != "" {
			t.Errorf("twice: %s", m[1])
		}
		table[m[1]] = m[2]
		if han.MatchString(m[2]) || strings.Contains(m[2], "!") {
			t.Errorf("not plain English: %s", m[2])
		}
		if !strings.Contains(m[2], "=>") && strings.Count(m[1], "{}") != strings.Count(m[2], "{}") {
			t.Errorf("other values in %q than in %q", m[2], m[1])
		}
	}
	files, _ := filepath.Glob("../../ui/js/*.js")
	if len(files) < 10 {
		t.Fatal(files)
	}
	for _, name := range files {
		name = filepath.Base(name)
		if name == "en.js" || name == "i18n.js" {
			continue
		}
		found, rest := words(comment.ReplaceAllString(read(name), ""))
		for _, key := range found {
			used[key] = true
			if table[key] == "" {
				t.Errorf("%s: no English for %q", name, key)
			}
		}
		rest = strings.ReplaceAll(regex.ReplaceAllString(rest, ""), "'中文'", "")
		for _, line := range strings.Split(rest, "\n") {
			if han.MatchString(line) {
				t.Errorf("%s: Chinese that is not translated: %.160s", name, line)
			}
		}
	}
	for key := range table {
		if !used[key] {
			t.Errorf("nobody says %q any more", key)
		}
	}
}
