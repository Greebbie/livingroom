package executor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Greebbie/livingroom/internal/lang"
)

// The agents spoken to over ACP. Cursor would be
//
//	acpAgent{name: "cursor", title: "Cursor", bin: "cursor-agent", args: []string{"--disable-auto-update", "acp"}, …}
//
// and Copilot {name: "copilot", args: []string{"--acp"}, …}.

// OpenCode is `opencode acp`. Tried against 2.5.1; version 2 is where the
// format of the settings below begins.
func OpenCode() Executor {
	e := acpAgent{name: "opencode", title: "opencode", args: []string{"acp"}, min: "2.0.0",
		env:     map[string]string{"OPENCODE_CLIENT": "acp", "OPENCODE_ENABLE_QUESTION_TOOL": "false", "OPENCODE_DISABLE_AUTOUPDATE": "1"},
		efforts: []string{"low", "medium", "high"}, setup: setupOpenCode,
		login: "请在终端中运行 opencode auth login",
	}.executor().(*cli)
	e.about = aboutOpenCode
	return e
}

type openCodeRule struct {
	Action   string `json:"action"`
	Resource string `json:"resource"`
	Effect   string `json:"effect"`
}

// setupOpenCode passes settings in OPENCODE_CONFIG_CONTENT. They come on top of
// the owner's own and of an opencode.json in the home, and touch neither.
func setupOpenCode(j Job, c *command) error {
	cfg := map[string]any{}
	// A question nobody sees would hold the run up; questions go to the outbox.
	// The variable above only does that before version 2.
	var rules []openCodeRule
	if launchOf("opencode", j.Mode).by == byHost {
		// Left to itself it asks about next to nothing. The last rule that fits
		// counts: everything asks, also the tools the owner has set up elsewhere,
		// except what only looks at things.
		rules = append(rules, openCodeRule{"*", "*", "ask"})
		for _, a := range []string{"read", "glob", "grep", "list", "websearch", "skill", "subagent", "todowrite", "todoread"} {
			rules = append(rules, openCodeRule{a, "*", "allow"})
		}
		rules = append(rules, openCodeRule{"read", "*.env", "ask"}, openCodeRule{"read", "*.env.*", "ask"}, openCodeRule{"external_directory", "*", "ask"})
	}
	rules = append(rules, openCodeRule{"question", "*", "deny"})
	cfg["permissions"] = rules
	if m := j.Conn.Model; m != "" {
		provider, model, ok := strings.Cut(m, "/")
		if !ok || provider == "" || model == "" {
			return lang.Errorf("opencode 的模型格式为 服务商/模型，例如 deepseek/deepseek-flash")
		}
		cfg["model"] = m
		if j.Conn.Key != "" || j.Conn.BaseURL != "" {
			// The settings name the variable, never the key.
			env := strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(provider)) + "_API_KEY"
			c.set[env] = j.Conn.Key
			if j.Conn.BaseURL != "" {
				cfg["providers"] = map[string]any{provider: map[string]any{
					"env": []string{env}, "package": "@opencode/ai/providers/openai-compatible",
					"settings": map[string]string{"baseURL": j.Conn.BaseURL},
					"models":   map[string]any{model: map[string]string{"name": model}},
				}}
			}
		}
	} else if j.Conn.Key != "" || j.Conn.BaseURL != "" {
		return lang.Errorf("通过连接使用 opencode 时，需填写模型，格式为 服务商/模型")
	}
	b, err := json.Marshal(cfg)
	c.set["OPENCODE_CONFIG_CONTENT"] = string(b)
	return err
}

// Antigravity is `agy acp`, Google's successor of the Gemini CLI. Tried against
// 1.6.4. Its modes are the choices of a setting of the session; only full access
// is a flag. The level of effort is a setting as well.
func Antigravity() Executor {
	e := acpAgent{name: Successor, title: "Antigravity", bin: "agy", args: []string{"acp"}, min: "1.6.0",
		efforts:     []string{"low", "medium", "high", "xhigh"},
		choosesMode: true,
		setup: func(j Job, c *command) error {
			if l := launchOf(Successor, j.Mode); l.by == byEngine {
				c.args = append(c.args, l.native)
			}
			return ownLogin("Antigravity", j)
		},
		login: "请在终端中运行 agy login",
	}.executor().(*cli)
	e.about = aboutAntigravity
	return e
}

// Grok is `grok agent stdio`. Tried against 1.0.116. Over ACP it has two modes:
// it asks, or it does not.
func Grok() Executor {
	e := acpAgent{name: "grok", title: "Grok", args: []string{"agent", "--no-leader"}, min: "1.0.0",
		efforts: []string{"low", "medium", "high", "xhigh"},
		setup: func(j Job, c *command) error {
			if l := launchOf("grok", j.Mode); l.by == byEngine {
				c.args = append(c.args, l.native)
			}
			c.args = append(c.args, "stdio")
			return ownLogin("Grok", j)
		},
		login: "请在终端中运行 grok login",
	}.executor().(*cli)
	e.about = aboutGrok
	return e
}

// ownLogin refuses a connection where we do not know which of the two would pay.
func ownLogin(title string, j Job) error {
	if j.Conn.Key != "" || j.Conn.BaseURL != "" {
		return lang.Errorf("%s 仅支持自身的登录方式，请将“连接”设为“本机登录”", title)
	}
	return nil
}

// Google replaced the Gemini CLI by Antigravity in June 2026. It lives on for
// companies and paid Cloud keys, so it still works where it is, and is not
// mentioned where it is not.
const Legacy, Successor = "gemini", "antigravity"

// Gemini is `gemini --acp`. Written from its source (packages/cli/src/acp) and
// tried with the fake agent of internal/acptest only, never with the real CLI.
func Gemini() Executor {
	return acpAgent{name: Legacy, title: "Gemini CLI（旧版）", args: []string{"--acp", "--approval-mode", "default"}, min: "0.68.0",
		env:    map[string]string{"GEMINI_CLI_TRUST_WORKSPACE": "true"}, // the home of a resident is no folder it has been told to trust
		models: []string{"gemini-3.8-flash", "gemini-4-argon"}, setup: setupGemini,
		login: "请在终端中运行 gemini 并登录",
	}.executor()
}

func setupGemini(j Job, c *command) error {
	if j.Conn.Model != "" {
		c.args = append(c.args, "-m", j.Conn.Model)
	}
	if j.Conn.Key == "" && j.Conn.BaseURL == "" {
		return nil
	}
	c.drop = []string{"GEMINI_API_KEY=", "GOOGLE_"} // a key for one endpoint must never reach another
	c.set["GEMINI_API_KEY"] = j.Conn.Key
	auth := "gemini-api-key"
	if j.Conn.BaseURL != "" {
		c.set["GOOGLE_GEMINI_BASE_URL"], auth = j.Conn.BaseURL, "gateway"
	}
	// A login the owner has chosen wins over the environment, and would then be
	// the one that pays. Only the system's settings come before it.
	const at = "GEMINI_CLI_SYSTEM_SETTINGS_PATH"
	theirs := os.Getenv(at)
	if theirs == "" {
		theirs = map[string]string{"darwin": "/Library/Application Support/GeminiCli/settings.json",
			"windows": `C:\ProgramData\gemini-cli\settings.json`}[runtime.GOOS]
		if theirs == "" {
			theirs = "/etc/gemini-cli/settings.json"
		}
	}
	if _, err := os.Stat(theirs); err == nil {
		return lang.Errorf("本机的 Gemini CLI 使用统一配置（%s），无法指定其他连接", theirs)
	}
	dir, err := os.MkdirTemp("", "livingroom-gemini-")
	if err != nil {
		return err
	}
	c.cleanup = func() { os.RemoveAll(dir) }
	c.set[at] = filepath.Join(dir, "settings.json")
	b, _ := json.Marshal(map[string]any{"security": map[string]any{"auth": map[string]string{"selectedType": auth}}})
	return os.WriteFile(c.set[at], b, 0o600)
}
