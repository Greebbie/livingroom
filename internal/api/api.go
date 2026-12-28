// Package api serves the HTTP API described in docs/API.md, plus the UI.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Greebbie/livingroom/internal/host"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/store"
)

type server struct{ h *host.Host }

type obj = map[string]any

// New returns the handler for everything the service serves.
func New(h *host.Host, ui fs.FS, gate *Gate) http.Handler {
	s := &server{h}
	m := http.NewServeMux()
	on := func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (int, any, error)) {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			code, v, err := fn(w, r)
			if err != nil {
				fail(w, err)
			} else if code != 0 {
				reply(w, code, v)
			}
		})
	}
	on("POST /api/session", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in struct {
			Code string `json:"code"`
		}
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		t, err := gate.exchange(in.Code)
		return 200, obj{"token": t}, err
	})
	on("GET /api/state", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		v, err := h.State()
		return 200, v, err
	})
	on("GET /api/settings", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		return 200, h.Settings(), nil
	})
	on("PATCH /api/settings", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in struct {
			Language string `json:"language"`
		}
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		v, err := h.SetLanguage(in.Language)
		return 200, v, err
	})
	on("POST /api/reload", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		return 200, obj{"server_time": h.Reload()}, nil
	})
	m.HandleFunc("GET /api/events", s.events)
	on("GET /api/options", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		v, err := h.Options(r.URL.Query().Get("fresh") == "1")
		return 200, v, err
	})
	on("GET /api/install", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		return 200, obj{"install": h.Install()}, nil
	})
	on("POST /api/install", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		if err := gate.check(r); err != nil {
			return 0, nil, err
		}
		if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t == "application/octet-stream" {
			v, err := h.InstallFrom(r.Body) // straight to the disk, it is large
			return 200, obj{"install": v}, err
		}
		var in struct {
			Path string `json:"path"`
		}
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		if in.Path != "" {
			v, err := h.InstallFile(in.Path)
			return 200, obj{"install": v}, err
		}
		v, err := h.StartInstall()
		return 202, obj{"install": v}, err
	})
	on("DELETE /api/install", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		return 200, obj{"install": h.StopInstall()}, nil
	})
	on("GET /api/sources/orca", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		v, err := h.OrcaBots(r.Context())
		return 200, obj{"bots": v}, err
	})
	on("POST /api/previews", s.preview)
	on("GET /api/connections", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		v, err := h.Connections()
		return 200, obj{"connections": v}, err
	})
	connection := func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in host.ConnectionPatch
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		v, err := h.SaveConnection(r.PathValue("id"), in)
		return 200, obj{"connection": v}, err
	}
	on("POST /api/connections", connection)
	on("PATCH /api/connections/{id}", connection)
	on("DELETE /api/connections/{id}", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		return 200, obj{"ok": true}, h.DeleteConnection(r.PathValue("id"))
	})
	on("POST /api/folders/check", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in struct {
			Path string `json:"path"`
		}
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		p, err := host.CheckFolder(in.Path)
		if err != nil {
			return 200, obj{"ok": false, "path": p, "message": err.Error()}, nil
		}
		return 200, obj{"ok": true, "path": p, "message": lang.T("此文件夹可以写入。")}, nil
	})
	on("POST /api/residents", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in host.MoveIn
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		if in.NeedsPerson() {
			if err := gate.check(r); err != nil {
				return 0, nil, err
			}
		}
		v, err := h.MoveIn(in)
		return 201, obj{"resident": v}, err
	})
	on("GET /api/residents/{id}", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		v, err := h.Card(r.PathValue("id"))
		return 200, v, err
	})
	on("PATCH /api/residents/{id}", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in host.Patch
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		if in.NeedsPerson() {
			if err := gate.check(r); err != nil {
				return 0, nil, err
			}
		}
		v, err := h.PatchResident(r.PathValue("id"), in)
		return 200, obj{"resident": v}, err
	})
	on("POST /api/residents/{id}/trial", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in struct {
			Automation string `json:"automation_id"`
		}
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		v, err := h.Trial(r.PathValue("id"), in.Automation)
		return 202, obj{"run": v}, err
	})
	on("POST /api/residents/{id}/allowance", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		v, err := h.Allowance(r.PathValue("id"))
		return 200, obj{"allowance": v}, err
	})
	on("POST /api/residents/{id}/look", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		v, err := h.NewLook(r.PathValue("id"))
		return 200, obj{"resident": v}, err
	})
	on("GET /api/residents/{id}/files", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		v, err := h.ReadFile(r.PathValue("id"), r.URL.Query().Get("path"))
		return 200, v, err
	})
	on("PUT /api/residents/{id}/files", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in host.File
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		if host.FileNeedsPerson(in.Path) {
			if err := gate.check(r); err != nil {
				return 0, nil, err
			}
		}
		v, err := h.WriteFile(r.PathValue("id"), in)
		return 200, v, err
	})
	on("POST /api/residents/{id}/skills", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in struct {
			Path string `json:"path"`
		}
		b, err := upload(w, r, &in)
		if err != nil {
			return 0, nil, err
		}
		added, skipped, err := h.AddSkills(r.PathValue("id"), b, in.Path)
		return 200, obj{"added": added, "skipped": skipped}, err
	})
	on("PATCH /api/residents/{id}/skills/{name}", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in struct {
			Enabled bool `json:"enabled"`
		}
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		return 200, obj{"ok": true}, h.SwitchSkill(r.PathValue("id"), r.PathValue("name"), in.Enabled)
	})
	on("DELETE /api/residents/{id}/skills/{name}", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		return 200, obj{"ok": true}, h.DeleteSkill(r.PathValue("id"), r.PathValue("name"))
	})
	on("PUT /api/residents/{id}/tools/{name}", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in host.ToolInput
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		return 200, obj{"ok": true}, h.PutTool(r.PathValue("id"), r.PathValue("name"), in)
	})
	on("DELETE /api/residents/{id}/tools/{name}", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		return 200, obj{"ok": true}, h.DeleteTool(r.PathValue("id"), r.PathValue("name"))
	})
	on("POST /api/residents/{id}/rest", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in struct {
			Until *time.Time `json:"until"`
		}
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		v, err := h.Rest(r.PathValue("id"), in.Until)
		return 200, obj{"resident": v}, err
	})
	on("POST /api/residents/{id}/resume", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		v, err := h.Resume(r.PathValue("id"))
		return 200, obj{"resident": v}, err
	})
	on("POST /api/residents/{id}/moveout", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		in := struct {
			Keep bool `json:"keep_deliveries"`
		}{true} // deleting results has to be asked for
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		p, err := h.MoveOut(r.PathValue("id"), in.Keep)
		return 200, obj{"ok": true, "kept_path": p}, err
	})
	on("POST /api/residents/{id}/chat", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in struct {
			Text  string `json:"text"`
			About string `json:"context_message_id"`
		}
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		msg, run, err := h.Chat(r.PathValue("id"), in.Text, in.About)
		return 202, obj{"message": msg, "run": run}, err
	})
	on("GET /api/residents/{id}/export", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		q := r.URL.Query()
		name, b, err := h.Export(r.PathValue("id"), q.Get("format") == "folder", q.Get("memory") == "1")
		if err != nil {
			return 0, nil, err
		}
		attach(w, name, "application/octet-stream")
		w.Write(b)
		return 0, nil, nil
	})
	on("POST /api/residents/{id}/export", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in struct {
			Dir    string `json:"dir"`
			Memory bool   `json:"memory"`
		}
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		p, err := h.ExportFolder(r.PathValue("id"), in.Dir, in.Memory)
		return 200, obj{"path": p}, err
	})
	automation := func(do func(string, host.AutomationInput) (*host.AutomationView, error)) func(http.ResponseWriter, *http.Request) (int, any, error) {
		return func(w http.ResponseWriter, r *http.Request) (int, any, error) {
			var in host.AutomationInput
			if err := body(r, &in); err != nil {
				return 0, nil, err
			}
			v, err := do(r.PathValue("id"), in)
			return 200, obj{"automation": v}, err
		}
	}
	on("POST /api/residents/{id}/automations", automation(h.AddAutomation))
	on("PATCH /api/automations/{id}", automation(h.PatchAutomation))
	on("DELETE /api/automations/{id}", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		return 200, obj{"ok": true}, h.DeleteAutomation(r.PathValue("id"))
	})
	on("POST /api/automations/{id}/today", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in struct {
			Action string `json:"action"`
			At     string `json:"at"`
		}
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		v, err := h.ChangeToday(r.PathValue("id"), in.Action, in.At)
		return 200, obj{"automation": v}, err
	})
	on("GET /api/messages", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		ms, box, err := h.Messages(store.MessageFilter{ResidentID: q.Get("resident"), Status: q.Get("status"), Before: q.Get("before"), Limit: limit})
		return 200, obj{"messages": ms, "mailbox": box}, err
	})
	on("POST /api/messages/{id}/read", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		v, err := h.Read(r.PathValue("id"))
		return 200, obj{"message": v}, err
	})
	on("POST /api/messages/{id}/actions/{key}", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		var in struct {
			Text string `json:"text"`
		}
		if err := body(r, &in); err != nil {
			return 0, nil, err
		}
		if must, err := h.NeedsPerson(r.PathValue("id")); err != nil {
			return 0, nil, err
		} else if must {
			if err := gate.check(r); err != nil {
				return 0, nil, err
			}
		}
		msg, run, opened, err := h.Act(r.PathValue("id"), r.PathValue("key"), in.Text)
		return 200, obj{"message": msg, "run": run, "delivery_id": opened}, err
	})
	op := func(do string) func(http.ResponseWriter, *http.Request) (int, any, error) {
		return func(w http.ResponseWriter, r *http.Request) (int, any, error) {
			if do != "" {
				if err := gate.check(r); err != nil {
					return 0, nil, err
				}
			}
			v, err := h.Operation(r.PathValue("id"), do)
			return 200, obj{"operation": v}, err
		}
	}
	on("GET /api/operations/{id}", op(""))
	for _, do := range []string{"confirm", "decline", "retry"} {
		on("POST /api/operations/{id}/"+do, op(do))
	}
	on("GET /api/deliveries/{id}", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		d, err := h.Delivery(r.PathValue("id"))
		if err != nil {
			return 0, nil, err
		}
		text, err := h.DeliveryText(d)
		return 200, obj{"delivery": d, "content": text, "raw_url": "/api/deliveries/" + d.ID + "/raw"}, err
	})
	on("GET /api/deliveries/{id}/raw", func(w http.ResponseWriter, r *http.Request) (int, any, error) {
		d, err := h.Delivery(r.PathValue("id"))
		if err != nil {
			return 0, nil, err
		}
		f, err := h.OpenDelivery(d)
		if err != nil {
			return 0, nil, err
		}
		defer f.Close()
		attach(w, d.FileName, d.Mime)
		http.ServeContent(w, r, d.FileName, d.CreatedAt, f)
		return 0, nil, nil
	})
	on("/api/", func(http.ResponseWriter, *http.Request) (int, any, error) {
		return 0, nil, &host.Error{Code: "not_found", Message: lang.T("没有此接口。")}
	})
	m.Handle("/", static(ui))
	return guard(m)
}

// guard keeps other web pages out: a foreign site must not be able to confirm
// an operation just because the browser can reach this port. Checking Host
// stops DNS rebinding, checking Origin stops cross-site requests.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.Host
		if n, _, err := net.SplitHostPort(r.Host); err == nil {
			name = n
		}
		ok := name == "localhost" || name == "127.0.0.1" || name == "::1" || name == "[::1]"
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			ok = ok && err == nil && u.Scheme == "http" && u.Host == r.Host
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
				ok = false
			}
		}
		if !ok {
			fail(w, &host.Error{Code: "forbidden", Message: lang.T("仅接受来自本机界面的请求。")})
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		next.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	var he *host.Error
	if !errors.As(err, &he) {
		log.Printf("internal error: %v", err)
		he = &host.Error{Code: "internal", Message: lang.T("LivingRoom 发生内部错误，详情请查看日志。")}
	}
	code := map[string]int{"bad_request": 400, "forbidden": 403, "no_token": 403, "not_found": 404, "conflict": 409, "too_large": 413}[he.Code]
	if code == 0 {
		code = 500
	}
	reply(w, code, obj{"error": obj{"code": he.Code, "message": he.Message}})
}

func body(r *http.Request, v any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
	if err != nil {
		return &host.Error{Code: "bad_request", Message: lang.T("请求未完成。")}
	}
	if len(b) > 1<<20 {
		return &host.Error{Code: "too_large", Message: lang.T("请求过大。")}
	}
	if len(b) == 0 {
		return nil
	}
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		return &host.Error{Code: "bad_request", Message: lang.T("Content-Type 必须为 application/json。")}
	}
	if err := json.Unmarshal(b, v); err != nil {
		return &host.Error{Code: "bad_request", Message: lang.T("请求中的 JSON 无效。")}
	}
	return nil
}

func attach(w http.ResponseWriter, name, ctype string) {
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
}

func (s *server) preview(w http.ResponseWriter, r *http.Request) (int, any, error) {
	var in host.SourceInput
	b, err := upload(w, r, &in)
	if err != nil {
		return 0, nil, err
	}
	var v *host.Preview
	if b != nil {
		v, err = s.h.PreviewZip(b)
	} else {
		v, err = s.h.PreviewSource(r.Context(), in)
	}
	return 200, v, err
}

// upload reads a request that is either a file or a JSON object. The bytes are
// nil when it was JSON.
func upload(w http.ResponseWriter, r *http.Request, in any) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, pack.MaxZip+1<<20)
	var src io.Reader = r.Body
	switch t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t {
	case "application/json":
		return nil, body(r, in)
	case "application/octet-stream", "application/zip":
	case "multipart/form-data":
		mr, err := r.MultipartReader()
		if err != nil {
			return nil, &host.Error{Code: "bad_request", Message: lang.T("上传格式不正确。")}
		}
		for {
			p, err := mr.NextPart()
			if err != nil {
				return nil, &host.Error{Code: "bad_request", Message: lang.T("上传内容缺少 file 字段。")}
			}
			if p.FormName() == "file" {
				src = p
				break
			}
		}
	default:
		return nil, &host.Error{Code: "bad_request", Message: lang.T("Content-Type 必须为 application/json、application/octet-stream 或 multipart/form-data。")}
	}
	b, err := io.ReadAll(io.LimitReader(src, pack.MaxZip+1))
	var mb *http.MaxBytesError
	if errors.As(err, &mb) || len(b) > pack.MaxZip {
		return nil, &host.Error{Code: "too_large", Message: lang.T("这个文件超过 20 MB。")}
	}
	if err != nil {
		return nil, &host.Error{Code: "bad_request", Message: lang.T("上传未完成。")}
	}
	return b, nil // never nil
}

func (s *server) events(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	sub, cancel := s.h.Subscribe()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	send := func(event string, v any) bool {
		b, err := json.Marshal(v)
		if err != nil {
			return false
		}
		rc.SetWriteDeadline(time.Now().Add(20 * time.Second)) // drop a client that stopped reading
		_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		return err == nil && rc.Flush() == nil
	}
	state := func() bool {
		v, err := s.h.State()
		if err != nil {
			log.Printf("state: %v", err)
			return false
		}
		return send("state", v)
	}
	if !state() {
		return
	}
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	var due <-chan time.Time
	for {
		dirty := sub.Dirty
		if due != nil {
			dirty = nil // already scheduled
		}
		select {
		case <-r.Context().Done():
			return
		case c, ok := <-sub.Changes:
			if !ok || !send("change", c) {
				return
			}
		case n := <-sub.Notices:
			if !send("notice", n) {
				return
			}
		case <-dirty:
			due = time.After(100 * time.Millisecond)
		case <-due:
			due = nil
			if !state() {
				return
			}
		case <-ping.C:
			rc.SetWriteDeadline(time.Now().Add(20 * time.Second))
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

// static serves the embedded UI. The Go file that embeds it is not part of it.
func static(ui fs.FS) http.Handler {
	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".go") {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/" {
			if _, err := fs.Stat(ui, "index.html"); err != nil {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				io.WriteString(w, lang.T("LivingRoom 正在运行，此版本不含界面。接口地址为 /api/state。\n"))
				return
			}
		}
		// Types are fixed here: on Windows the registry can say .js is text/plain.
		for ext, t := range map[string]string{".js": "text/javascript", ".css": "text/css", ".html": "text/html", ".svg": "image/svg+xml", ".json": "application/json"} {
			if strings.HasSuffix(r.URL.Path, ext) {
				w.Header().Set("Content-Type", t+"; charset=utf-8")
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}
