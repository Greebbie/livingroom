package importer

import (
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
)

// Ability is one thing a resident could do once it lives here, for whoever has
// to decide whether to let it in.
type Ability struct {
	What   string `json:"what"`
	Detail string `json:"detail"`
}

// Abilities are what the files define: the tools it would start, the external
// actions with every address they reach, and when it would wake up. What it does
// in a shell is not in any file; the permission mode is about that.
func (d *Draft) Abilities() []Ability {
	out, h := []Ability{}, d.Home
	add := func(what string, parts ...string) {
		out = append(out, Ability{lang.T(what), strings.Join(parts, " · ")})
	}
	for _, t := range h.Tools {
		if t.URL != "" {
			add("工具", t.Name, lang.Sprintf("开启后连接 %s", t.URL))
		} else {
			add("工具", t.Name, lang.Sprintf("开启后在本机运行 %s", strings.Join(append([]string{t.Command}, t.Args...), " ")))
		}
	}
	for i := range h.Actions {
		a := &h.Actions[i]
		parts := []string{a.Title}
		if to := addresses(a, h.Manifest.Services); len(to) > 0 {
			parts = append(parts, lang.Sprintf("确认后连接 %s", lang.Comma(to)))
		}
		if c := a.Commands(); len(c) > 0 {
			parts = append(parts, lang.Sprintf("确认后在本机运行 %s", strings.Join(c, "；")))
		}
		add("外部操作", parts...)
	}
	for _, a := range h.Automations {
		parts := []string{a.Name, a.When()}
		if f := a.On.Folder; filepath.IsAbs(f) || path.IsAbs(f) || strings.HasPrefix(f, "~") {
			parts = append(parts, lang.Sprintf("监视 %s", f))
		} else if f != "" {
			parts = append(parts, lang.Sprintf("监视成果位置中的“%s”", f))
		}
		add("日程", parts...)
	}
	return out
}

// addresses are the places an action reaches over HTTP, each once: a system the
// owner gives the address of, or the server written in the file.
func addresses(a *pack.Action, services []pack.Service) []string {
	var out []string
	for _, u := range a.URLs() {
		at := server(u)
		// Only a path may follow the owner's address. "{{conn.base}}@elsewhere" is elsewhere.
		if rest, ok := strings.CutPrefix(u, "{{conn.base}}"); ok && (rest == "" || strings.ContainsRune("/?#", rune(rest[0]))) {
			for _, s := range services {
				if s.Name == a.Service && s.BaseURL != "" {
					at = lang.Sprintf("“%s”（%s）", s.Title, s.BaseURL)
				} else if s.Name == a.Service {
					at = lang.Sprintf("“%s”（地址由你填写）", s.Title)
				}
			}
		}
		if !slices.Contains(out, at) {
			out = append(out, at)
		}
	}
	return out
}

// server is an address without its path. Whatever is not plainly one is shown whole.
func server(s string) string {
	if u, err := url.Parse(s); err == nil && u.User == nil && u.Host != "" && !strings.Contains(u.Host, "{{") {
		return u.Scheme + "://" + u.Host
	}
	return s
}
