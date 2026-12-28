package pack

import "strings"

// yaml reads the part of YAML that front matter uses: nested maps and lists,
// plain, quoted and block scalars, and one-line flow collections. Every scalar
// is a string. Anything else is read as text rather than refused.
func yaml(src string) any {
	p := &yamlLines{lines: strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")}
	return p.node(0)
}

type yamlLines struct {
	lines []string
	i     int
}

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

// peek skips blank lines and comments.
func (p *yamlLines) peek() (string, int, bool) {
	for ; p.i < len(p.lines); p.i++ {
		if t := strings.TrimSpace(p.lines[p.i]); t != "" && t[0] != '#' {
			return t, indentOf(p.lines[p.i]), true
		}
	}
	return "", 0, false
}

func isItem(t string) bool { return t == "-" || strings.HasPrefix(t, "- ") }

func (p *yamlLines) node(min int) any {
	t, in, ok := p.peek()
	if !ok || in < min {
		return ""
	}
	if isItem(t) {
		list := []any{}
		for {
			t, at, ok := p.peek()
			if !ok || at != in || !isItem(t) {
				return list
			}
			rest := strings.TrimLeft(t[1:], " ")
			if rest == "" {
				p.i++
				list = append(list, p.node(in+1))
				continue
			}
			if k, _ := splitKey(rest); k != "" && rest[0] != '{' && rest[0] != '[' {
				// "- key: value" starts a map whose keys stand where "key" does.
				p.lines[p.i] = strings.Repeat(" ", in+len(t)-len(rest)) + rest
				list = append(list, p.node(in+1))
				continue
			}
			p.i++
			list = append(list, p.scalar(rest, in))
		}
	}
	m := map[string]any{}
	for {
		t, at, ok := p.peek()
		if !ok || at != in {
			return m
		}
		k, v := splitKey(t)
		p.i++
		if k == "" {
			continue
		}
		if v == "" {
			n, at, ok := p.peek()
			switch {
			case ok && at > in:
				m[k] = p.node(in + 1)
			case ok && at == in && isItem(n):
				m[k] = p.node(in)
			default:
				m[k] = ""
			}
			continue
		}
		m[k] = p.scalar(v, in)
	}
}

// splitKey cuts "key: value". The key is "" when there is none.
func splitKey(t string) (key, val string) {
	if t[0] == '"' || t[0] == '\'' {
		if end := strings.IndexByte(t[1:], t[0]); end >= 0 && strings.HasPrefix(t[end+2:], ":") {
			return t[1 : end+1], uncomment(t[end+3:])
		}
		return "", ""
	}
	if i := strings.Index(t+" ", ": "); i > 0 {
		return strings.TrimSpace(t[:i]), uncomment((t + " ")[i+1:])
	}
	return "", ""
}

func uncomment(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || v[0] == '#' {
		return ""
	}
	if v[0] != '"' && v[0] != '\'' {
		if i := strings.Index(v, " #"); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
	}
	return v
}

// scalar reads a value that started on the line before p.i, whose key or dash
// stood at the given indent.
func (p *yamlLines) scalar(v string, indent int) any {
	if v[0] == '|' || v[0] == '>' {
		var out []string
		at := -1
		for ; p.i < len(p.lines); p.i++ {
			l := p.lines[p.i]
			if strings.TrimSpace(l) == "" {
				out = append(out, "")
				continue
			}
			if indentOf(l) <= indent {
				break
			}
			if at < 0 {
				at = indentOf(l)
			}
			out = append(out, l[min(at, indentOf(l)):])
		}
		sep := "\n"
		if v[0] == '>' {
			sep = " "
		}
		return strings.TrimSpace(strings.Join(out, sep))
	}
	if v[0] == '[' || v[0] == '{' {
		if x, rest := flow(v); strings.TrimSpace(rest) == "" {
			return x
		}
		return v
	}
	for p.i < len(p.lines) && strings.TrimSpace(p.lines[p.i]) != "" && indentOf(p.lines[p.i]) > indent {
		v += " " + strings.TrimSpace(p.lines[p.i]) // a wrapped line
		p.i++
	}
	return unquote(v)
}

func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) < 2 || v[0] != v[len(v)-1] {
		return v
	}
	switch v[0] {
	case '\'':
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'")
	case '"':
		return strings.NewReplacer(`\\`, `\`, `\"`, `"`, `\n`, "\n", `\t`, "\t").Replace(v[1 : len(v)-1])
	}
	return v
}

func flow(s string) (v any, rest string) {
	s = strings.TrimSpace(s)
	word := func(stop string) string {
		i := 0
		if s != "" && (s[0] == '"' || s[0] == '\'') {
			for i = 1; i < len(s) && s[i] != s[0]; i++ {
				if s[i] == '\\' {
					i++
				}
			}
			i = min(i+1, len(s))
		}
		for i < len(s) && !strings.ContainsRune(stop, rune(s[i])) {
			i++
		}
		w := s[:i]
		s = s[i:]
		return unquote(w)
	}
	if s == "" {
		return "", ""
	}
	closer := byte(']')
	list, m := []any{}, map[string]any{}
	switch s[0] {
	case '{':
		closer = '}'
	case '[':
	default:
		w := word(",]}")
		return w, s
	}
	for s = strings.TrimSpace(s[1:]); s != "" && s[0] != closer; {
		n := len(s)
		if closer == '}' {
			k := word(":,}")
			var x any = ""
			if strings.HasPrefix(s, ":") {
				x, s = flow(s[1:])
			}
			m[k] = x
		} else {
			var x any
			x, s = flow(s)
			list = append(list, x)
		}
		if s = strings.TrimSpace(s); strings.HasPrefix(s, ",") {
			s = strings.TrimSpace(s[1:])
		} else if len(s) == n {
			break
		}
	}
	if s != "" {
		s = s[1:]
	}
	if closer == '}' {
		return m, s
	}
	return list, s
}

// FrontMatter splits a Markdown file into its front matter and its body.
func FrontMatter(src string) (map[string]any, string) {
	src = strings.TrimPrefix(strings.ReplaceAll(src, "\r\n", "\n"), "\ufeff")
	if rest, ok := strings.CutPrefix(src, "---\n"); ok {
		if head, body, ok := strings.Cut(rest+"\n", "\n---\n"); ok {
			if m, ok := yaml(head).(map[string]any); ok {
				return m, strings.TrimLeft(strings.TrimSuffix(body, "\n"), "\n")
			}
		}
	}
	return map[string]any{}, src
}

// Text reads a scalar out of front matter; "" when it is not one.
func Text(m map[string]any, key string) string { s, _ := m[key].(string); return s }
