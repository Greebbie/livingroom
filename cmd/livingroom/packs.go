package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Greebbie/livingroom/internal/api"
	"github.com/Greebbie/livingroom/internal/host"
	"github.com/Greebbie/livingroom/internal/importer"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
)

// load reads a resident from a folder or a zip, whatever app it comes from.
func load(kind, path string) (*importer.Draft, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return importer.FromPath(kind, path)
}

// writeNew never replaces something that is already there.
func writeNew(out io.Writer, dest string, b []byte) error {
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		fmt.Fprintf(out, lang.T("已写入 %s，%d 字节\n"), dest, len(b))
	}
	return err
}

// Sentences for lang.T.
var groups = map[string]string{importer.Ready: "可直接使用", importer.Reconnect: "需重新连接", importer.Left: "不迁移"}

func printRows(out io.Writer, name string, rows []importer.Row) {
	fmt.Fprintln(out, name)
	for _, r := range rows {
		fmt.Fprintf(out, lang.T("  %s  %s：%s\n"), lang.T(groups[r.Group]), r.What, oneLine(r.Detail))
	}
}

func packCmd(home string, args []string, out io.Writer) error {
	usage := lang.Errorf("用法：livingroom pack check|build|export <…> [输出位置]")
	if len(args) < 2 {
		return usage
	}
	fs := flag.NewFlagSet("pack "+args[0], flag.ContinueOnError)
	fs.SetOutput(out)
	memory := fs.Bool("memory", false, lang.T("包含记忆（不含运行日志）"))
	folder := fs.Bool("folder", false, lang.T("导出为 <名称>-export 文件夹，供 Orca 导入"))
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() < 1 || fs.NArg() > 2 {
		return usage
	}
	from, dest := fs.Arg(0), fs.Arg(1)
	switch args[0] {
	case "check", "build":
		d, err := load("folder", from)
		if err != nil {
			return err
		}
		printRows(out, d.Home.Manifest.Name, d.Rows)
		if args[0] == "check" {
			return nil
		}
		b, err := pack.ZipFiles(d.Home.Package(*memory))
		if err != nil {
			return err
		}
		if dest == "" {
			if dest = d.Home.Manifest.ID; dest == "" {
				dest = host.SafeName(d.Home.Manifest.Name)
			}
			dest += ".resident"
		}
		return writeNew(out, dest, b)
	case "export":
		c, err := connect(home)
		if err != nil {
			return err
		}
		defer c.close()
		at := "/api/residents/" + url.PathEscape(from)
		if *folder {
			if dest == "" {
				dest = "."
			}
			if dest, err = filepath.Abs(dest); err != nil {
				return err
			}
			in, _ := json.Marshal(map[string]any{"dir": dest, "memory": *memory})
			var got struct{ Path string }
			if err := c.call("POST", at+"/export", "application/json", in, &got); err != nil {
				return err
			}
			fmt.Fprintln(out, lang.T("已写入"), got.Path)
			return nil
		}
		if *memory {
			at += "/export?memory=1"
		} else {
			at += "/export"
		}
		b, name, err := c.fetch(at)
		if err != nil {
			return err
		}
		if dest == "" {
			dest = name
		}
		return writeNew(out, dest, b)
	}
	return lang.Errorf("pack 没有子命令 %s", args[0])
}

// conn talks to the running service, or to a private one in this process when
// none is running. Either way it is the same API the window uses.
type conn struct {
	base  string
	close func()
}

func connect(home string) (*conn, error) {
	if base, ok := reach(home); ok {
		return &conn{base, func() {}}, nil
	}
	h, err := host.Open(host.Config{Home: home, System: lang.System()})
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		h.Close()
		return nil, err
	}
	srv := newServer(h, api.NewGate()) // nothing here decides for the owner
	go srv.Serve(ln)
	return &conn{"http://" + ln.Addr().String(), func() { srv.Close(); h.Close() }}, nil
}

func apiError(code int, b []byte) error {
	var e struct {
		Error host.Error `json:"error"`
	}
	if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
		return fmt.Errorf("%s", e.Error.Message)
	}
	return lang.Errorf("服务返回 %d", code)
}

// fetch downloads a file and returns the name it was sent with.
func (c *conn) fetch(path string) ([]byte, string, error) {
	r, err := http.Get(c.base + path)
	if err != nil {
		return nil, "", err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, "", err
	}
	if r.StatusCode != 200 {
		return nil, "", apiError(r.StatusCode, b)
	}
	_, p, err := mime.ParseMediaType(r.Header.Get("Content-Disposition"))
	return b, host.SafeName(p["filename"]), err
}

func (c *conn) call(method, path, ctype string, body []byte, out any) error {
	req, err := http.NewRequest(method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", ctype)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	if r.StatusCode > 299 {
		return apiError(r.StatusCode, b)
	}
	return json.Unmarshal(b, out)
}

type pairs map[string]string

func (p pairs) String() string { return "" }
func (p pairs) Set(s string) error {
	k, v, ok := strings.Cut(s, "=")
	if !ok || k == "" {
		return lang.Errorf("格式应为 名称=值")
	}
	p[k] = v
	return nil
}

func movein(ctx context.Context, home string, args []string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("movein", flag.ContinueOnError)
	fs.SetOutput(out)
	blanks, services := pairs{}, pairs{}
	source := fs.String("source", "folder", lang.T("路径类型：resident、openclaw 或 folder（自动识别）"))
	name := fs.String("name", "", lang.T("使用其他名称"))
	fs.Var(blanks, "blank", lang.T("填写项，`名称=内容`，可重复使用"))
	fs.Var(services, "service", lang.T("外部系统的地址，`名称=地址`，可重复使用"))
	ex := fs.String("executor", "", lang.T("运行引擎：claude、codex、antigravity、grok 或 opencode，默认使用本机已安装的"))
	model := fs.String("model", "", lang.T("模型名称"))
	effort := fs.String("effort", "", lang.T("思考深度"))
	baseURL := fs.String("base-url", "", lang.T("模型服务的地址，默认使用本机登录"))
	keys := fs.String("keys", "", lang.T("密钥文件的路径，- 表示从标准输入读取。JSON 格式：{\"model\":\"…\",\"tickets\":\"…\"}"))
	dir := fs.String("dir", "", lang.T("成果位置"))
	trial := fs.Bool("trial", false, lang.T("入住后试运行一次并等待完成"))
	begin := fs.Bool("start", false, lang.T("开启全部日程"))
	if len(args) == 0 {
		args = []string{"-h"}
	}
	path := ""
	if !strings.HasPrefix(args[0], "-") {
		path, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if path == "" {
		path = fs.Arg(0)
	}
	if path == "" {
		return lang.Errorf("请指定一个文件夹或 .resident 文件")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	key := map[string]string{}
	if *keys != "" { // never as an argument: those show up in process lists and shell history
		var b []byte
		if *keys == "-" {
			b, err = io.ReadAll(in)
		} else {
			b, err = os.ReadFile(*keys)
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, &key); err != nil {
			return lang.Errorf("密钥文件必须为 JSON 格式")
		}
	}
	c, err := connect(home)
	if err != nil {
		return err
	}
	defer c.close()

	const js = "application/json"
	var pv host.Preview
	b, _ := json.Marshal(host.SourceInput{Source: *source, Path: path})
	if err := c.call("POST", "/api/previews", js, b, &pv); err != nil {
		return err
	}
	printRows(out, pv.Name, pv.Rows)
	req := host.MoveIn{Token: pv.Token, Blanks: blanks, DeliveryDir: *dir, Services: map[string]host.ServiceInput{}}
	if *name != "" {
		req.Name = name
	}
	m := host.ModelInput{Executor: pv.Model.Executor, Model: pv.Model.Model, Effort: pv.Model.Effort}
	if *ex != "" && *ex != m.Executor {
		m = host.ModelInput{Executor: *ex}
	}
	if *model != "" {
		m.Model = *model
	}
	if *effort != "" {
		m.Effort = *effort
	}
	if *baseURL == "" && pv.Connection != nil && m.Executor == pv.Model.Executor {
		*baseURL = pv.Connection.BaseURL
	}
	if *baseURL != "" || key["model"] != "" {
		m.Connection = &host.ConnectionInput{BaseURL: *baseURL, APIKey: key["model"]}
	}
	req.Model = &m
	for _, s := range pv.Services {
		req.Services[s.Name] = host.ServiceInput{BaseURL: services[s.Name], APIKey: key[s.Name]}
		delete(services, s.Name)
	}
	for n := range services {
		return lang.Errorf("没有名为 %s 的外部系统", n)
	}
	if b, err = json.Marshal(req); err != nil {
		return err
	}
	var got struct {
		Resident host.ResidentView `json:"resident"`
	}
	if err := c.call("POST", "/api/residents", js, b, &got); err != nil {
		return err
	}
	id := got.Resident.ID
	fmt.Fprintf(out, lang.T("%s 已入住，id 为 %s\n"), got.Resident.Name, id)
	if *trial {
		if err := waitTrial(ctx, c, id, out); err != nil {
			return err
		}
	}
	if !*begin {
		return nil
	}
	var card host.Card
	if err := c.call("GET", "/api/residents/"+id, js, nil, &card); err != nil {
		return err
	}
	for _, a := range card.Settings.Automations {
		var on struct {
			Automation host.AutomationView `json:"automation"`
		}
		if err := c.call("PATCH", "/api/automations/"+a.ID, js, []byte(`{"enabled":true}`), &on); err != nil {
			return err
		}
		fmt.Fprintf(out, lang.T("%s：%s\n"), on.Automation.Name, on.Automation.WhenText)
	}
	return nil
}

func waitTrial(ctx context.Context, c *conn, id string, out io.Writer) error {
	var tr struct {
		Run struct{ ID string } `json:"run"`
	}
	if err := c.call("POST", "/api/residents/"+id+"/trial", "application/json", nil, &tr); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
		var card struct {
			Runs     []struct{ ID, Status, Reason string }
			Messages []struct {
				Kind, Title, Body string
				NeedsYou          bool `json:"needs_you"`
			}
		}
		if err := c.call("GET", "/api/residents/"+id, "application/json", nil, &card); err != nil {
			return err
		}
		for _, m := range card.Messages {
			if m.Kind == "permission" && m.NeedsYou { // nothing here can answer it
				fmt.Fprintf(out, lang.T("正在等待批准，请在 LivingRoom 窗口中处理：%s\n"), oneLine(m.Body))
				return nil
			}
		}
		for _, r := range card.Runs {
			if r.ID != tr.Run.ID || r.Status == "queued" || r.Status == "running" {
				continue
			}
			for i := len(card.Messages) - 1; i >= 0; i-- {
				m := card.Messages[i]
				fmt.Fprintf(out, "[%s] %s %s\n", m.Kind, m.Title, oneLine(m.Body))
			}
			return nil
		}
	}
}
