package pack

import (
	"regexp"

	"github.com/Greebbie/livingroom/internal/lang"
)

var placeholder = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.]+)\s*\}\}`)

// Render fills {{name}} in one pass. Values are never scanned again, so text
// written by a model or a customer cannot smuggle in another placeholder.
func Render(tmpl string, lookup func(string) (string, bool), escape func(string) string) (string, error) {
	var missing string
	out := placeholder.ReplaceAllStringFunc(tmpl, func(m string) string {
		key := placeholder.FindStringSubmatch(m)[1]
		v, ok := lookup(key)
		if !ok {
			missing = key
			return m
		}
		if escape != nil && key != "conn.base" {
			v = escape(v)
		}
		return v
	})
	if missing != "" {
		return "", lang.Errorf("模板中的 {{%s}} 没有值", missing)
	}
	return out, nil
}

// Placeholders lists the names used in a template.
func Placeholders(tmpl string) []string {
	var out []string
	for _, m := range placeholder.FindAllStringSubmatch(tmpl, -1) {
		out = append(out, m[1])
	}
	return out
}
