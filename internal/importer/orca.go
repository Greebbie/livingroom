package importer

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/quiet"
)

// Orca reads bots from an Orca on this machine. It runs two list commands and
// opens files under Dir. It never writes there and never runs anything else.
type Orca struct {
	Dir string // ~/.orca/bots
	Bin string // "" when Orca is not installed
}

// FindOrca looks where Orca itself says it is, then in PATH.
func FindOrca() Orca {
	name := os.Getenv("ORCA_CLI_COMMAND")
	if name == "" {
		name = "orca"
	}
	bin, err := exec.LookPath(name)
	if err != nil {
		return Orca{}
	}
	dir := os.Getenv("LIVINGROOM_ORCA_BOTS") // tests and trials with made-up bots
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Orca{}
		}
		dir = filepath.Join(home, ".orca", "bots")
	}
	return Orca{dir, bin}
}

func (o Orca) Available() bool { return o.Bin != "" }

type OrcaBot struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Agent   string `json:"agent"`
	Purpose string `json:"purpose"`
	Paused  bool   `json:"paused"`
}

func (o Orca) list(ctx context.Context, what string, result any) error {
	if !o.Available() {
		return lang.Errorf("本机未安装 Orca")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, o.Bin, what, "list", "--json")
	quiet.Hide(cmd)
	cmd.WaitDelay = time.Second
	b, err := cmd.Output()
	if err != nil {
		return lang.Errorf("Orca 没有响应，请打开 Orca 后重试")
	}
	var v struct {
		Result json.RawMessage `json:"result"`
	}
	if json.Unmarshal(b, &v) != nil || json.Unmarshal(v.Result, result) != nil {
		return lang.Errorf("无法识别 Orca 的响应，版本可能不兼容")
	}
	return nil
}

func (o Orca) Bots(ctx context.Context) ([]OrcaBot, error) {
	var r struct {
		Bots []struct {
			ID, Name, Agent, Specialty string
			Paused                     bool
		}
	}
	if err := o.list(ctx, "bot", &r); err != nil {
		return nil, err
	}
	out := []OrcaBot{}
	for _, b := range r.Bots {
		out = append(out, OrcaBot{b.ID, b.Name, b.Agent, pack.Purpose(b.Specialty), b.Paused})
	}
	return out, nil
}

// folder finds a bot's folder by the id in its bot.json; the folder name is free.
func (o Orca) folder(id string) (string, error) {
	es, err := os.ReadDir(o.Dir)
	if err != nil {
		return "", lang.Errorf("无法读取 Orca 的 bot 文件夹")
	}
	for _, e := range es {
		var b struct{ ID string }
		raw, err := os.ReadFile(filepath.Join(o.Dir, e.Name(), "bot.json"))
		if err == nil && json.Unmarshal(raw, &b) == nil && b.ID == id {
			return filepath.Join(o.Dir, e.Name()), nil
		}
	}
	return "", lang.Errorf("这个 bot 的文件不在本机")
}

func (o Orca) Read(ctx context.Context, id string) (*Draft, error) {
	bots, err := o.Bots(ctx)
	if err != nil {
		return nil, err
	}
	var bot *OrcaBot
	for i := range bots {
		if bots[i].ID == id {
			bot = &bots[i]
		}
	}
	if bot == nil {
		return nil, lang.Errorf("Orca 中没有这个 bot")
	}
	dir, err := o.folder(id)
	if err != nil {
		return nil, err
	}
	files, skipped, err := pack.ReadDir(dir, notGenerated)
	if err != nil {
		return nil, err
	}
	d := &Draft{Source: "orca", Home: &pack.Home{Files: map[string][]byte{}}}
	for _, s := range skipped { // links and journal are expected; the rest is worth saying
		if !strings.HasPrefix(s, ".") && s != "memory/journal/" {
			d.left = append(d.left, s)
		}
	}
	for _, n := range []string{"bot.json", "AGENTS.md", "CLAUDE.md", "GEMINI.md"} { // Orca writes these itself
		delete(files, n)
	}
	if b, err := os.ReadFile(filepath.Join(dir, ".orca", "bot-tools.json")); err == nil {
		d.tools(b, "bot-tools.json")
	}
	var r struct {
		Automations []struct {
			ID, Name, Prompt, Rrule, Timezone, MissedRunPolicy string
			Bot                                                *struct{ BotID string }
		}
	}
	if err := o.list(ctx, "automations", &r); err != nil {
		d.add(Left, "日程", "%s", err)
	}
	for _, a := range r.Automations {
		if a.Bot == nil || a.Bot.BotID != id {
			continue
		}
		if a.Rrule == "" {
			d.add(Left, "日程", "%s：仅运行一次，不迁移", a.Name)
			continue
		}
		missed := "catch_up"
		if strings.Contains(a.MissedRunPolicy, "skip") {
			missed = "skip"
		}
		d.automation(pack.Automation{ID: a.ID, Name: a.Name, Prompt: a.Prompt, Cron: a.Rrule, Timezone: a.Timezone, Missed: missed})
	}
	switch agent := strings.ToLower(bot.Agent); {
	case strings.HasPrefix(agent, "claude"):
		d.Home.Manifest.Agent = "claude"
	case agent == "codex" || agent == "opencode" || agent == "gemini" || agent == "antigravity" || agent == "grok":
		d.Home.Manifest.Agent = agent
	default:
		d.add(Reconnect, "模型", "%s", lang.Sprintf("Orca 中使用 %s，此处不可用，请更换", bot.Agent))
	}
	d.add(Reconnect, "模型", "Orca 未提供模型和思考深度，使用默认值")
	d.add(Left, "聊天和登录", "不迁移聊天记录、日志和连接器登录")
	return d.gather(files, bot.Name)
}
