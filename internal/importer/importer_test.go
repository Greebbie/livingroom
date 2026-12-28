package importer

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Greebbie/livingroom/internal/pack"
)

func fixture(t *testing.T) Orca {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	dir, _ := filepath.Abs("testdata/orca")
	return Orca{Dir: filepath.Join(dir, "bots"), Bin: filepath.Join(dir, "orca")}
}

func rows(d *Draft, group, what string) (out []string) {
	for _, r := range d.Rows {
		if r.Group == group && r.What == what {
			out = append(out, r.Detail)
		}
	}
	return
}

func all(d *Draft) string {
	var b strings.Builder
	for n, f := range d.Home.Files {
		b.WriteString(n + "\n" + string(f) + "\n")
	}
	for _, r := range d.Rows {
		b.WriteString(r.What + r.Detail + "\n")
	}
	b.Write(pack.JSON(d.Home.Tools))
	b.Write(pack.JSON(d.Home.Automations))
	return b.String()
}

func has(t *testing.T, d *Draft, names ...string) {
	t.Helper()
	var got []string
	for n := range d.Home.Files {
		got = append(got, n)
	}
	slices.Sort(got)
	slices.Sort(names)
	if !slices.Equal(got, names) {
		t.Errorf("files\n got  %q\n want %q", got, names)
	}
}

func clean(t *testing.T, d *Draft) {
	t.Helper()
	if s := all(d); strings.Contains(s, "SENTINEL") || strings.Contains(s, "abc123def456") || strings.Contains(s, "Aa123456") {
		t.Error("something came over that must not:\n", s)
	}
	for _, a := range d.Home.Automations {
		if a.Enabled {
			t.Error("arrived switched on:", a.Name)
		}
	}
	for _, x := range d.Home.Tools {
		if x.Enabled {
			t.Error("arrived switched on:", x.Name)
		}
	}
}

func TestOrca(t *testing.T) {
	o := fixture(t)
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv("ORCA_LOG", log)
	bots, err := o.Bots(context.Background())
	if err != nil || len(bots) != 2 || bots[0].Name != "潮汐" || bots[0].Purpose != "替码头值班的人看潮水表。" || !bots[1].Paused {
		t.Fatal(bots, err)
	}
	d, err := o.Read(context.Background(), "bot-tide")
	if err != nil {
		t.Fatal(err)
	}
	has(t, d, "SOUL.md", "MEMORY.md", "memory/berths.md", "skills/tide-table/SKILL.md", "skills/tide-table/scripts/pick.py")
	clean(t, d)
	h := d.Home
	if h.Manifest.Name != "潮汐" || h.Manifest.Agent != "codex" || !strings.Contains(string(h.Files["skills/tide-table/scripts/pick.py"]), `os.environ["TIDE_TOKEN"]`) {
		t.Fatal(h.Manifest, string(h.Files["skills/tide-table/scripts/pick.py"]))
	}
	if as := h.Automations; len(as) != 2 || as[0].Cron != "30 6 * * *" || as[0].Timezone != "Asia/Taipei" || as[0].Missed != "catch_up" || as[1].Missed != "skip" {
		t.Fatal(as)
	}
	if ts := h.Tools; len(ts) != 2 || ts[0].Name != "charts" || !slices.Equal(ts[0].Keys, []string{"CHARTS_KEY"}) || ts[1].URL != "https://harbor.example.com/mcp" {
		t.Fatal(ts)
	}
	if len(rows(d, Left, "日程")) != 2 || len(rows(d, Left, "密钥")) != 1 || len(rows(d, Reconnect, "工具")) != 2 || len(rows(d, Reconnect, "模型")) != 1 {
		t.Fatal(d.Rows)
	}
	// A bot on an agent we do not have gets the default and is told so.
	d, err = o.Read(context.Background(), "bot-gull")
	if err != nil || d.Home.Manifest.Agent != "" || len(rows(d, Reconnect, "模型")) != 2 || len(d.Home.Automations) != 1 {
		t.Fatal(d, err)
	}
	if _, err := o.Read(context.Background(), "nobody"); err == nil {
		t.Fatal("made somebody up")
	}
	b, _ := os.ReadFile(log)
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l != "bot list --json" && l != "automations list --json" {
			t.Error("ran orca", l)
		}
	}
	if (Orca{}).Available() {
		t.Error("available without a command")
	}
}

func TestOpenClawWorkspace(t *testing.T) {
	d, err := FromPath("openclaw", abs(t, "testdata/openclaw/workspace"))
	if err != nil {
		t.Fatal(err)
	}
	has(t, d, "SOUL.md", "MEMORY.md", "memory/2026-12-20.md", "memory/user.md", "memory/identity.md", "memory/imported-tools.md", "skills/stock-count/SKILL.md")
	clean(t, d)
	soul := string(d.Home.Files["SOUL.md"])
	if d.Home.Manifest.Name != "掌柜" || !strings.HasPrefix(soul, "# 掌柜\n") || !strings.Contains(soul, "## How I work\n\n### 每次开工\n\n- 先看昨天的记录。") || !strings.Contains(soul, "## Never") {
		t.Fatal(d.Home.Manifest.Name, soul)
	}
	if s := pack.Skills(d.Home.Files); len(s) != 1 || s[0].Description != "从货架左边开始数。" {
		t.Fatal(s)
	}
}

func TestOpenClawTemplate(t *testing.T) {
	d, err := FromPath("openclaw", abs(t, "testdata/openclaw/template"))
	if err != nil {
		t.Fatal(err)
	}
	has(t, d, "SOUL.md", "skills/close-up/SKILL.md")
	clean(t, d)
	if d.Home.Manifest.Name != "夜班" || !strings.HasPrefix(string(d.Home.Files["SOUL.md"]), "# 夜班\n\n打烊") {
		t.Fatal(string(d.Home.Files["SOUL.md"]))
	}
	as := d.Home.Automations
	if len(as) != 1 || as[0].ID != "close" || as[0].Cron != "0 22 * * 1-6" || as[0].Timezone != "Asia/Shanghai" || as[0].Prompt != "列出打烊前要做的事。\n一行一件。" {
		t.Fatal(as)
	}
	ts := d.Home.Tools
	if len(ts) != 2 || ts[0].URL != "https://board.example.com/mcp" || !slices.Equal(ts[1].Args, []string{"-y", "shop-mcp", "--api-key"}) || !slices.Equal(ts[1].Keys, []string{"SHOP_KEY"}) {
		t.Fatal(ts)
	}
	if s := pack.Skills(d.Home.Files); s[0].Description != "打烊的步骤， 按顺序做。" {
		t.Fatal(s)
	}
	if len(rows(d, Left, "技能")) != 1 || len(rows(d, Left, "日程")) != 1 {
		t.Fatal(d.Rows)
	}
}

func abs(t *testing.T, p string) string {
	t.Helper()
	a, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAnyFolder(t *testing.T) {
	// The fixture, plus everything that has no business in a repository.
	base := t.TempDir()
	dir := filepath.Join(base, "老账-export")
	if err := os.CopyFS(dir, os.DirFS("testdata/folder/老账-export")); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{".env", ".env.local", "auth.json", "config.yml", "data.db", "x.sqlite", "server.pem", "my.key", "API_TOKENS.md", "secrets.md",
		"passwords.txt", "logs/run.md", "credentials/a.md", ".git/HEAD.md", "node_modules/x.md", "sessions/s.md", "vault/v.md"} {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, n)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, n), []byte("REFUSED-SENTINEL"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d, err := FromPath("folder", dir)
	if err != nil {
		t.Fatal(err)
	}
	has(t, d, "SOUL.md", "MEMORY.md", "memory/imported-notes-2025-小结.md", "skills/reconcile/SKILL.md")
	clean(t, d)
	if as := d.Home.Automations; len(as) != 1 || as[0].Prompt != "对上个月的账。" || as[0].Missed != "skip" {
		t.Fatal(as)
	}
	m, _ := pack.FrontMatter(string(d.Home.Files["skills/reconcile/SKILL.md"]))
	if pack.Text(m, "name") != "reconcile" || pack.Text(m, "description") != "对账的步骤。" || pack.Text(m, "license") != "MIT" {
		t.Fatal(m)
	}
	// The same folder as a zip, whatever it was picked as.
	files := map[string][]byte{}
	filepath.WalkDir(base, func(p string, e os.DirEntry, _ error) error {
		if !e.IsDir() {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(base, p)
			files[filepath.ToSlash(rel)] = b
		}
		return nil
	})
	z, err := pack.ZipFiles(files)
	if err != nil {
		t.Fatal(err)
	}
	d2, err := FromZip(z)
	if err != nil || d2.Home.Manifest.Name != "老账" || len(d2.Home.Files) != len(d.Home.Files) {
		t.Fatal(d2, err)
	}
	clean(t, d2)
	if _, err := FromPath("folder", t.TempDir()); err == nil {
		t.Fatal("an empty folder moved in")
	}
}

func TestOversizedAndLinkedFilesStayOut(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "SOUL.md"), []byte("# 甲\n\n乙。\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "big.md"), make([]byte, pack.MaxFile+1), 0o600)
	want := []string{"big.md"}
	if os.Symlink("/etc/hosts", filepath.Join(dir, "hosts.md")) == nil {
		want = append(want, "hosts.md")
	}
	d, err := FromPath("folder", dir)
	if err != nil {
		t.Fatal(err)
	}
	has(t, d, "SOUL.md")
	if got := rows(d, Left, "文件"); len(got) != 1 || got[0] != strings.Join(want, "、") {
		t.Fatal(got)
	}
}

func TestNew(t *testing.T) {
	d, err := New(" 小记 ", "替我记账。\n")
	if err != nil || d.Home.Manifest.Name != "小记" || pack.Purpose(string(d.Home.Files["SOUL.md"])) != "替我记账。" {
		t.Fatal(d, err)
	}
	if _, err := New("小记", ""); err == nil {
		t.Fatal("no purpose")
	}
}

// A folder somebody worked in with Claude Code or Codex: the instructions, the
// MCP servers and the skills come along, the settings of the CLI do not.
func TestProjectFolder(t *testing.T) {
	dir := t.TempDir()
	for n, s := range map[string]string{
		"CLAUDE.md":                      "# Rules\n\nRead first, then write.\n",
		".mcp.json":                      `{"mcpServers":{"notes":{"command":"npx","args":["notes"]}}}`,
		".claude/settings.json":          `{"model":"x"}`,
		".claude/skills/brief/SKILL.md":  "---\nname: brief\ndescription: d\n---\nfrom claude\n",
		".claude/skills/brief/form.md":   "form\n",
		".agents/skills/brief/SKILL.md":  "---\nname: brief\ndescription: d\n---\nfrom codex\n",
		".agents/skills/weekly/SKILL.md": "---\nname: weekly\ndescription: d\n---\nx\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(n))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d, err := FromPath("folder", dir)
	if err != nil {
		t.Fatal(err)
	}
	has(t, d, "SOUL.md", "skills/brief/SKILL.md", "skills/brief/form.md", "skills/weekly/SKILL.md")
	if len(d.Home.Tools) != 1 || !strings.Contains(string(d.Home.Files["SOUL.md"]), "Read first") || !strings.Contains(string(d.Home.Files["skills/brief/SKILL.md"]), "from claude") {
		t.Fatal(all(d))
	}
	if left := rows(d, Left, "文件"); len(left) != 1 || !strings.Contains(left[0], ".claude/") {
		t.Fatal(left)
	}
}

func TestProjectSkillsStayInFolder(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(other, "skills", "brief"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "skills", "brief", "SKILL.md"), []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(dir, ".agents")); err != nil {
		t.Skip(err)
	}
	files := map[string][]byte{}
	projectSkills(dir, files)
	if len(files) != 0 {
		t.Fatal(files)
	}
}
