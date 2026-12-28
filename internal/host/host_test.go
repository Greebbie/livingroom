package host_test

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/host"
	"github.com/Greebbie/livingroom/internal/pack"
)

const slow = `{"beats":[
 {"write":"early.md","content":"先写好的一份"},
 {"outbox":{"type":"delivery","title":"先写好的","file":"early.md","summary":"s"}},
 {"step":"正在看第 1 个来源","wait_ms":60000}]}`

// §6.6: a run cut off by a restart is explained and not silently repeated.
func TestInterruptedRun(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "scout", map[string]string{"mock/morning_brief.json": slow}), nil)
	id := str(w.do("POST", "/api/residents/"+r+"/trial", nil), "run", "id")
	eventually(t, "the run at work", func() bool {
		return str(w.do("GET", "/api/state", nil), "residents", 0, "run", "step") == "正在看第 1 个来源"
	})
	if again := str(w.do("POST", "/api/residents/"+r+"/trial", nil), "run", "id"); again != id {
		t.Fatal("a second click started a second trial")
	}
	w.restart()
	time.Sleep(50 * time.Millisecond)
	if run := w.run(r, id); run["status"] != "interrupted" {
		t.Fatal(run)
	}
	if n := len(get(w.do("GET", "/api/residents/"+r, nil), "runs").([]any)); n != 1 {
		t.Fatal("repeated by itself")
	}
	var fail M
	delivered := 0
	for _, m := range w.messages("resident=" + r) {
		switch str(m, "kind") {
		case "failure":
			fail = m.(M)
		case "delivery":
			delivered++
		}
	}
	if fail == nil || fail["needs_you"] != true || delivered != 1 {
		t.Fatal(fail, delivered)
	}
	for range 3 { // pressing it repeatedly makes one new run
		w.do("POST", "/api/messages/"+str(fail, "id")+"/actions/rerun", nil)
	}
	if n := len(get(w.do("GET", "/api/residents/"+r, nil), "runs").([]any)); n != 2 {
		t.Fatal(n)
	}
}

func TestAskContinuesOnce(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "scout", nil), nil)
	w.do("POST", "/api/residents/"+r+"/chat", M{"text": "交期这条展开讲讲"})
	var ask M
	eventually(t, "the question", func() bool {
		if ws := w.messages("status=waiting"); len(ws) == 1 {
			ask = ws[0].(M)
		}
		return ask != nil
	})
	if code, _ := w.try("POST", "/api/messages/"+str(ask, "id")+"/actions/answer", M{"text": " "}); code != 400 {
		t.Fatal("an empty answer was accepted")
	}
	w.do("POST", "/api/messages/"+str(ask, "id")+"/actions/answer", M{"text": "看看库存"})
	got := w.do("POST", "/api/messages/"+str(ask, "id")+"/actions/opt1", nil)["message"]
	if str(got, "resolution") != "看看库存" {
		t.Fatal("a second press replaced the answer", got)
	}
	eventually(t, "the continuation", func() bool { return str(w.messages("")[0], "body") != "" && str(w.messages("")[0], "kind") == "note" })
	if n := len(get(w.do("GET", "/api/residents/"+r, nil), "runs").([]any)); n != 2 {
		t.Fatal(n)
	}
}

// §6.10: use a resident thoroughly, export it both ways, and look for any trace.
func TestExportIsClean(t *testing.T) {
	w := newWorld(t, clock.Real{})
	src := packOf(t, "penny", map[string]string{"mock/chat.json": `{"beats":[
		{"write":"memory/m.md","content":"MEMORY-SENTINEL\ntoken: abc123SECRET99\n"},{"write":"notes/x.md","content":"SCRIBBLE-SENTINEL"},
		{"outbox":{"type":"note","text":"NOTE-SENTINEL"}}]}`})
	r := w.moveIn(src, M{"blanks": M{"people": "ANSWER-SENTINEL"},
		"model": M{"executor": "mock", "model": "m", "connection": M{"base_url": "https://model.example.com/URL-SENTINEL", "api_key": "MODEL-KEY-SENTINEL"}}})
	w.do("PUT", "/api/residents/"+r+"/tools/board", M{"url": "https://board.example.com/mcp", "keys": []string{"Authorization"}, "values": M{"Authorization": "TOOL-KEY-SENTINEL"}, "enabled": true})
	op := str(w.proposal(r), "operation", "id")
	w.confirm(op)
	w.opState(op, "succeeded")
	w.do("POST", "/api/residents/"+r+"/chat", M{"text": "CHAT-SENTINEL"})
	eventually(t, "the note", func() bool {
		for _, m := range w.messages("") {
			if str(m, "body") == "NOTE-SENTINEL" {
				return true
			}
		}
		return false
	})
	w.idle(r)

	fetch := func(query string) (map[string][]byte, string) {
		res, err := http.Get(w.srv.URL + "/api/residents/" + r + "/export" + query)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		files, top, err := pack.ReadZip(b)
		if err != nil {
			t.Fatal(err, string(b))
		}
		return files, top
	}
	before, _, _ := pack.ReadZip(src)
	for _, q := range []string{"", "?memory=1", "?format=folder", "?format=folder&memory=1"} {
		files, top := fetch(q)
		memory := strings.Contains(q, "memory")
		for f, c := range files {
			for _, bad := range []string{"KEY-SENTINEL", "URL-SENTINEL", "CHAT-", "NOTE-", "SCRIBBLE-", "abc123SECRET99", serviceKey, "T-1042", w.tsrv.URL, w.home, w.out, r} {
				if bytes.Contains(c, []byte(bad)) && !strings.HasPrefix(f, "mock/") {
					t.Errorf("%s: %s contains %s", q, f, bad)
				}
			}
			if !memory && (strings.HasPrefix(strings.ToLower(f), "memory") || (bytes.Contains(c, []byte("ANSWER-")))) {
				t.Error(q, "has memory:", f)
			}
			if strings.Contains(f, "journal") || strings.Contains(f, "deliver") || strings.Contains(f, "outbox") || strings.HasPrefix(f, ".") || f == "AGENTS.md" {
				t.Error(q, "has", f)
			}
		}
		if memory && (!bytes.Contains(files["MEMORY.md"], []byte("ANSWER-SENTINEL")) || !bytes.Contains(files["memory/m.md"], []byte("MEMORY-SENTINEL"))) {
			t.Error(q, "lost the memory")
		}
		for _, f := range []string{"SOUL.md", "skills/minutes/SKILL.md", "skills/follow-up/SKILL.md"} {
			if !bytes.Equal(files[f], before[f]) {
				t.Errorf("%s: %s changed", q, f)
			}
		}
		if folder := strings.Contains(q, "folder"); folder {
			if top != "小秘-export" || !bytes.Contains(files["automations.md"], []byte("- folder: 会议记录")) || files["resident.json"] != nil || files["tools.json"] != nil {
				t.Error(q, top, string(files["automations.md"]))
			}
		} else if _, left, _, err := pack.ParseHome(files); err != nil || len(left) > 0 {
			t.Error(q, err, left)
		}
	}
	// On disk, for Orca to read, and never over something else.
	dir := t.TempDir()
	p := str(w.do("POST", "/api/residents/"+r+"/export", M{"dir": dir}), "path")
	if _, err := os.Stat(filepath.Join(p, "skills", "minutes", "SKILL.md")); err != nil || p != filepath.Join(dir, "小秘-export") {
		t.Fatal(p, err)
	}
	if code, _ := w.try("POST", "/api/residents/"+r+"/export", M{"dir": dir}); code != 409 {
		t.Fatal("wrote over an export", code)
	}
	// A key the owner pasted into the soul keeps the whole export back, unless the
	// scrubbing already took it out.
	w.do("PUT", "/api/residents/"+r+"/files", M{"path": "SOUL.md", "text": "# 小秘\n\n用 MODEL-KEY-SENTINEL 登录。\n"})
	if code, out := w.try("GET", "/api/residents/"+r+"/export", nil); code != 409 || strings.Contains(str(out, "error", "message"), "SENTINEL") {
		t.Error("exported a key", code, out)
	}

	w.do("PUT", "/api/residents/"+r+"/files", M{"path": "SOUL.md", "text": string(before["SOUL.md"])})

	// And no endpoint gives the keys back.
	for _, p := range []string{"/api/state", "/api/residents/" + r, "/api/messages", "/api/operations/" + op, "/api/connections", "/api/options"} {
		res, _ := http.Get(w.srv.URL + p)
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if bytes.Contains(b, []byte("KEY-SENTINEL")) || bytes.Contains(b, []byte(serviceKey)) {
			t.Error(p, "returns a key")
		}
	}
	db, _ := os.ReadFile(filepath.Join(w.home, "livingroom.db"))
	wal, _ := os.ReadFile(filepath.Join(w.home, "livingroom.db-wal"))
	if all := append(db, wal...); bytes.Contains(all, []byte("TOOL-KEY-SENTINEL")) || bytes.Contains(all, []byte(serviceKey)) {
		t.Error("a key is in the database")
	}
	if s := w.read(r, "tools.json"); strings.Contains(s, "KEY-SENTINEL") || !strings.Contains(s, "${Authorization}") {
		t.Error(s)
	}
	if st, err := os.Stat(filepath.Join(w.home, "secrets.json")); err != nil || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o600) {
		t.Error(st, err)
	}
}

// §6.9, as far as the host itself goes: what a resident hands over can only
// come from its own home.
func TestOutboxCannotReachOut(t *testing.T) {
	w := newWorld(t, clock.Real{})
	other := w.moveIn(packOf(t, "scout", nil), nil)
	secret := w.where(other, "memory", "private.md")
	if err := os.WriteFile(secret, []byte("别人的记录"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := w.moveIn(packOf(t, "penny", map[string]string{"mock/day_end.json": `{"beats":[
		{"outbox":{"type":"delivery","title":"a","file":"../小研/memory/private.md"}},
		{"outbox":{"type":"delivery","title":"b","file":"link.md"}},
		{"outbox":{"type":"propose","action":"rm_rf","content":{"a":"b"}}},
		{"outbox":{"type":"propose","action":"create_ticket","content":{"customer":"c","task":"t","owner":"o","due":"d","minutes_file":"x.md","hidden":"h"}}},
		{"outbox":{"type":"nonsense"}}]}`}), nil)
	if runtime.GOOS != "windows" {
		if err := os.Symlink(secret, w.where(r, "link.md")); err != nil {
			t.Fatal(err)
		}
	}
	id := str(w.do("POST", "/api/residents/"+r+"/trial", nil), "run", "id")
	eventually(t, "the run to end", func() bool { return w.run(r, id)["status"] == "empty" })
	ms := w.messages("resident=" + r)
	// Five rejections and one decision about the empty run.
	if len(ms) != 6 || str(ms[0], "kind") != "failure" || str(ms[0], "actions", 0, "key") != "rerun" {
		t.Fatal(ms)
	}
	for _, m := range ms[1:] {
		if str(m, "kind") != "note" || get(m, "delivery") != nil || get(m, "operation") != nil {
			t.Error(m)
		}
	}
	if left, _ := os.ReadDir(w.where(r, "outbox")); len(left) != 0 {
		t.Error(left)
	}
}

func TestMoveInAndOut(t *testing.T) {
	w := newWorld(t, clock.Real{})
	z := packOf(t, "scout", map[string]string{"mock/morning_brief.json": slow})
	pv := w.do("POST", "/api/previews", z)
	in := M{"token": pv["token"], "model": M{"executor": "mock"}, "blanks": M{"length": "十页"}}
	if code, _ := w.try("POST", "/api/residents", in); code != 400 {
		t.Fatal("an answer outside the options was accepted")
	}
	in["blanks"] = M{}
	r := str(w.do("POST", "/api/residents", in), "resident", "id") // a failed try does not spend the token
	if code, _ := w.try("POST", "/api/residents", in); code != 400 {
		t.Fatal("the token worked twice")
	}
	for range host.MaxResidents - 1 {
		w.moveIn(z, nil)
	}
	pv = w.do("POST", "/api/previews", z)
	in["token"] = pv["token"]
	if code, _ := w.try("POST", "/api/residents", in); code != 409 {
		t.Fatal("one too many", code)
	}
	if es, _ := os.ReadDir(filepath.Join(w.home, "residents")); len(es) != host.MaxResidents {
		t.Fatal("a refused move-in left a folder")
	}
	home := w.where(r)
	w.do("POST", "/api/residents/"+r+"/trial", nil)
	eventually(t, "something handed over", func() bool { es, _ := os.ReadDir(filepath.Join(home, "outbox")); return len(es) > 0 })
	out := w.do("POST", "/api/residents/"+r+"/moveout", M{"keep_deliveries": true}) // stops the slow run
	kept, _ := filepath.Glob(filepath.Join(str(out, "kept_path"), "*", "early.md"))
	if len(kept) != 1 {
		t.Fatal(out)
	}
	if code, _ := w.try("GET", "/api/residents/"+r, nil); code != 404 {
		t.Fatal(code)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatal("the folder is still there")
	}
	w.restart()
	if n := len(get(w.do("GET", "/api/state", nil), "residents").([]any)); n != host.MaxResidents-1 {
		t.Fatal(n)
	}
}

// Another web page must not be able to press a button here.
func TestForeignPagesAreRefused(t *testing.T) {
	w := newWorld(t, clock.Real{})
	for _, h := range []http.Header{
		{"Origin": {"http://evil.example"}}, {"Origin": {"null"}}, {"Sec-Fetch-Site": {"cross-site"}}, {"Host": {"evil.example"}},
	} {
		req, _ := http.NewRequest("POST", w.srv.URL+"/api/operations/x/confirm", nil)
		req.Header = h
		if v := h.Get("Host"); v != "" {
			req.Host = v
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Error(h, res.StatusCode)
		}
	}
	req, _ := http.NewRequest("GET", w.srv.URL+"/api/state", nil)
	req.Header.Set("Origin", w.srv.URL)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 200 {
		t.Error("our own page was refused", err)
	}
}

func TestEvents(t *testing.T) {
	w := newWorld(t, clock.Real{})
	res, err := http.Get(w.srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	seen := make(chan string, 1000)
	go func() {
		buf, all := make([]byte, 4096), ""
		for {
			n, err := res.Body.Read(buf)
			all += string(buf[:n])
			seen <- all
			if err != nil {
				close(seen)
				return
			}
		}
	}()
	wait := func(want string) {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for {
			select {
			case s := <-seen:
				if strings.Contains(s, want) {
					return
				}
			case <-timeout:
				t.Fatal("no ", want)
			}
		}
	}
	wait("event: state\ndata: {")
	w.moveIn(packOf(t, "scout", nil), nil)
	wait(`event: change` + "\n" + `data: {"type":"resident"`)
	wait(`"name":"小研"`)
}

// A button marked open only shows the delivery. The others still wake the resident.
func TestOpenButtonStartsNoRun(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "scout", nil), nil)
	w.do("POST", "/api/residents/"+r+"/trial", nil)
	var brief M
	idle := func() bool { return get(w.do("GET", "/api/state", nil), "residents", 0, "run") == nil }
	eventually(t, "the brief", func() bool {
		for _, m := range w.messages("resident=" + r) {
			if str(m, "kind") == "delivery" {
				brief = m.(M)
			}
		}
		return brief != nil && idle()
	})
	runs := func() int { return len(get(w.do("GET", "/api/residents/"+r, nil), "runs").([]any)) }
	if get(brief, "actions", 0, "open") != true || get(brief, "actions", 1, "open") != false {
		t.Fatal(brief["actions"])
	}
	before, path := runs(), "/api/messages/"+str(brief, "id")+"/actions/"
	for range 2 {
		got := w.do("POST", path+str(brief, "actions", 0, "key"), nil)
		if got["run"] != nil || str(got, "delivery_id") == "" || got["delivery_id"] != get(brief, "delivery", "id") {
			t.Fatal(got)
		}
		m := got["message"]
		if get(m, "read_at") == nil || get(m, "resolved_at") != nil || len(get(m, "actions").([]any)) != 3 {
			t.Fatal("opening is reading, not deciding", m)
		}
	}
	if n := runs(); n != before || !idle() {
		t.Fatal("opening started a run", before, n)
	}
	got := w.do("POST", path+str(brief, "actions", 1, "key"), nil)
	if got["run"] == nil || got["delivery_id"] != "" || runs() != before+1 {
		t.Fatal("an ordinary button must start a run", got)
	}
}

// Short stored values are in ordinary text as well. They must neither stop the
// export of the examples nor change a word in them.
func TestExportWithShortStoredKeys(t *testing.T) {
	for _, name := range []string{"scout", "penny"} {
		w := newWorld(t, clock.Real{})
		src := packOf(t, name, nil)
		r := w.moveIn(src, nil)
		for i, v := range []string{"the", "8", "2026", "brief", "一", "skill"} {
			w.do("PUT", "/api/residents/"+r+"/tools/t"+strconv.Itoa(i), M{"url": "https://example.invalid", "keys": []string{"Authorization"}, "values": M{"Authorization": v}, "enabled": true})
		}
		home, _, err := pack.ReadZip(src)
		if err != nil {
			t.Fatal(err)
		}
		before, _, _, err := pack.ParseHome(home)
		if err != nil {
			t.Fatal(err)
		}
		for _, folder := range []bool{true, false} {
			_, files, err := w.h.ExportFiles(r, folder, false)
			if err != nil {
				t.Fatal(name, folder, err)
			}
			n := 0
			for f, b := range before.Files {
				if f == "SOUL.md" || strings.HasPrefix(f, "skills/") {
					if n++; !bytes.Equal(b, files[f]) {
						t.Errorf("%s folder=%v: %s changed\n%s\n---\n%s", name, folder, f, b, files[f])
					}
				}
			}
			if n < 2 {
				t.Fatal("nothing compared", name)
			}
		}
	}
}

func TestExportBlocksShortStoredKey(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "scout", nil), nil)
	w.do("PUT", "/api/residents/"+r+"/tools/board", M{"url": "https://example.invalid", "keys": []string{"Authorization"}, "values": M{"Authorization": "q7R6s2"}, "enabled": true})
	if err := os.WriteFile(w.where(r, "SOUL.md"), []byte("# Scout\n\nq7R6s2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []bool{true, false} {
		if _, _, err := w.h.ExportFiles(r, folder, false); err == nil {
			t.Error("exported stored key", folder)
		}
	}
}
