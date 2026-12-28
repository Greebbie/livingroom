package outbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/Greebbie/livingroom/internal/lang"
)

// Small models get the idea right and the letter wrong. Parse accepts what can
// only mean one thing: a code fence around the JSON, a list of objects, a real
// line break inside a string, a comma too many, words after the end, and the
// usual other names for the fields. It never makes up content.
func Parse(b []byte) ([]Item, error) {
	b = bytes.TrimSpace(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")))
	if i := bytes.IndexAny(b, "{["); i > 0 { // a fence, or a word of introduction
		b = b[i:]
	}
	raw, err := first(b)
	if err != nil {
		if raw, err = first(mend(b)); err != nil {
			return nil, lang.Errorf("JSON 不完整。整个文件只能包含一个 JSON 对象，字符串中的换行写成 \\n，双引号写成 \\\"")
		}
	}
	var list []json.RawMessage
	if raw[0] == '[' {
		if json.Unmarshal(raw, &list) != nil || len(list) == 0 || len(list) > 20 {
			return nil, lang.Errorf("必须为单个 JSON 对象，不能是列表")
		}
	} else {
		list = []json.RawMessage{raw}
	}
	var out []Item
	for _, x := range list {
		it, err := object(x)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}

// first takes the first JSON value and lets go of a closing fence or a remark
// after it. More JSON after it is a second thing in one file, which counts too.
func first(b []byte) (json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	var all []json.RawMessage
	for {
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			if len(all) == 0 {
				return nil, err
			}
			var syntax *json.SyntaxError
			if err != io.EOF && !errors.As(err, &syntax) {
				return nil, err // cut off in the middle of the next one
			}
			break
		}
		if raw[0] != '{' && raw[0] != '[' {
			if len(all) == 0 {
				return nil, errors.New("not an object")
			}
			break
		}
		all = append(all, raw)
	}
	if len(all) == 1 {
		return all[0], nil
	}
	return json.Marshal(all)
}

// mend escapes control characters inside strings and drops commas before a
// closing bracket.
func mend(b []byte) []byte {
	var out []byte
	in, esc := false, false
	for i, c := range b {
		switch {
		case esc:
			esc = false
		case in && c == '\\':
			esc = true
		case c == '"':
			in = !in
		case in && c < ' ':
			q, _ := json.Marshal(string(rune(c)))
			out = append(out, q[1:len(q)-1]...)
			continue
		case !in && c == ',':
			if rest := bytes.TrimLeft(b[i+1:], " \t\r\n"); len(rest) > 0 && (rest[0] == '}' || rest[0] == ']') {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

var kinds = map[string]string{
	"delivery": "delivery", "deliver": "delivery", "deliverable": "delivery", "交付": "delivery",
	"ask": "ask", "question": "ask", "提问": "ask",
	"propose": "propose", "proposal": "propose", "提议": "propose",
	"note": "note", "message": "note", "notes": "note", "说明": "note",
}

// others are names a field also goes by, for the kinds where that is clear.
var others = map[string]map[string][]string{
	"delivery": {"file": {"path", "file_path", "filename", "filepath"}, "summary": {"text", "description", "body"}, "title": {"name"}},
	"ask":      {"question": {"title"}, "options": {"choices"}, "text": {"context", "body", "description"}},
	"propose":  {"content": {"fields", "params", "parameters", "payload", "arguments"}, "action": {"name", "operation"}, "text": {"reason", "body", "summary"}},
	"note":     {"text": {"content", "message", "body", "note", "summary"}},
}

func object(raw json.RawMessage) (Item, error) {
	var it Item
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return it, lang.Errorf("必须为 JSON 对象，例如 {\"type\":\"note\",\"text\":\"…\"}")
	}
	if len(m) == 1 { // {"delivery":{…}}
		for k, v := range m {
			var inner map[string]json.RawMessage
			if kinds[strings.ToLower(k)] != "" && json.Unmarshal(v, &inner) == nil && inner != nil {
				m = inner
				m["type"], _ = json.Marshal(k)
			}
		}
	}
	var kind string
	json.Unmarshal(m["type"], &kind)
	if k := kinds[strings.ToLower(strings.TrimSpace(kind))]; k != "" {
		kind = k
	} else if kind == "" {
		for _, x := range [][2]string{{"action", "propose"}, {"question", "ask"}, {"file", "delivery"}, {"text", "note"}} {
			if _, ok := m[x[0]]; ok {
				kind = x[1]
				break
			}
		}
	}
	m["type"], _ = json.Marshal(kind)
	for name, alias := range others[kind] {
		for _, a := range alias {
			if _, ok := m[name]; ok {
				break
			}
			if v, ok := m[a]; ok {
				m[name] = v
				delete(m, a)
			}
		}
	}
	// A list of {"label":…} is a list of labels.
	var opts []Button
	if json.Unmarshal(m["options"], &opts) == nil && m["options"] != nil {
		names := []string{}
		for _, o := range opts {
			names = append(names, o.Label)
		}
		m["options"], _ = json.Marshal(names)
	}
	if kind == "note" && m["text"] == nil {
		if t := m["title"]; t != nil {
			m["text"] = t
			delete(m, "title")
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return it, err
	}
	if err := json.Unmarshal(b, &it); err != nil {
		var kind *json.UnmarshalTypeError
		if errors.As(err, &kind) && kind.Field != "" {
			return it, lang.Errorf("%s 的格式不正确，请参照示例", kind.Field)
		}
		return it, lang.Errorf("字段格式不正确，请参照示例")
	}
	return it, nil
}
