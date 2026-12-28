package pack

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func sample(t *testing.T, name string) map[string][]byte {
	t.Helper()
	f, skipped, err := ReadDir("../../packs/zh/"+name, nil)
	if err != nil || len(skipped) > 0 {
		t.Fatal(err, skipped)
	}
	return f
}

func TestRoundTrip(t *testing.T) {
	a, left, scrubbed, err := ParseHome(sample(t, "penny"))
	if err != nil || len(left) > 0 || scrubbed > 0 {
		t.Fatal(err, left, scrubbed)
	}
	z1, _ := ZipFiles(a.Package(false))
	f, _, err := ReadZip(z1)
	if err != nil {
		t.Fatal(err)
	}
	b, _, _, err := ParseHome(f)
	if err != nil {
		t.Fatal(err)
	}
	if z2, _ := ZipFiles(b.Package(false)); !bytes.Equal(z1, z2) || !reflect.DeepEqual(a.Automations, b.Automations) {
		t.Fatal("not stable")
	}
}

func TestRefuses(t *testing.T) {
	edit := func(name, old, new string) func(map[string][]byte) {
		return func(f map[string][]byte) {
			s := strings.Replace(string(f[name]), old, new, 1)
			if s == string(f[name]) {
				t.Fatalf("%q is not in %s", old, name)
			}
			f[name] = []byte(s)
		}
	}
	const act = "actions/create_ticket.json"
	for what, fn := range map[string]func(map[string][]byte){
		"no soul":                          func(f map[string][]byte) { delete(f, "SOUL.md") },
		"no manifest":                      func(f map[string][]byte) { delete(f, "resident.json") },
		"unknown look":                     edit("resident.json", `"owl"`, `"dragon"`),
		"bad time":                         edit("automations.json", `0 16 * * 5`, `0 26 * * 5`),
		"two triggers":                     edit("automations.json", `"cron": "0 16 * * 5"`, `"cron": "0 16 * * 5", "on": {"folder": "x"}`),
		"bad pattern":                      edit("automations.json", `"match": ""`, `"match": "["`),
		"undeclared service":               edit("resident.json", `"tickets"`, `"tockets"`),
		"key in a body":                    edit(act, `"source": "{{minutes_file}}"`, `"source": "{{conn.key}}"`),
		"key in a url":                     edit(act, `/tickets?op={{op_id}}`, `/tickets?op={{op_id}}&k={{conn.key}}`),
		"unknown placeholder":              edit(act, `{{customer}}`, `{{custmer}}`),
		"number from submit":               edit(act, `"{{customer}}"`, `"{{result.id}}"`),
		"a proposed field chooses the dir": edit(act, `"root": "{{delivery_dir}}"`, `"root": "{{customer}}"`),
	} {
		f := sample(t, "penny")
		fn(f)
		if _, _, _, err := ParseHome(f); err == nil {
			t.Error("accepted:", what)
		}
	}
	for _, n := range []string{"../x", `skills\..\x`, "skills/../../x", "/etc/x"} {
		z, _ := ZipFiles(map[string][]byte{n: nil, "a": nil})
		if _, _, err := ReadZip(z); err == nil {
			t.Error("accepted path", n)
		}
	}
}

func TestRefusedNames(t *testing.T) {
	for _, n := range []string{".env", ".env.local", "a/.ENV", "auth.json", "config.yaml", "config.yml", "openclaw.json", "x.db", "x.sqlite", "a.pem", "b.key",
		"my-secret.md", "Token.txt", "credentials.json", "password.md", "credentials/a.md", "x/devices/a", "identity/a", "sessions/a", "vault/a", "mcp-tokens/a", "logs/a", "sandboxes/a", ".git/a", "a/node_modules/b"} {
		if !Refused(n) {
			t.Error("let in", n)
		}
	}
	for _, n := range []string{"SOUL.md", "IDENTITY.md", "memory/identity.md", "keys.md", "skills/a/config.json", "environment.md"} {
		if Refused(n) {
			t.Error("refused", n)
		}
	}
}

func TestScrub(t *testing.T) {
	bad := []string{"key sk-abcdefghijklmnop1234", "- API key: abc123xyz", "密码：hunter22", "password is correcthorsebattery", "token = `ghx99887766`", "Authorization: Bearer abcdefghijklmnop123456", "**Secret:** zz-1234567", "用 ghp_abcdefghijklmnopqrstuvwxyz012345 登录"}
	good := []string{"token 用完就停。", "The token: refreshed every day by hand", "密码：放在 1Password 里", "API_KEY=$MY_KEY", "password: <ask the owner>", "api key: {{conn.key}}", "关键 key point: write short"}
	for _, l := range bad {
		if s, n := Scrub("a\n"+l+"\nb\n", false); n != 1 || s != "a\nb\n" {
			t.Errorf("kept %q", l)
		}
	}
	for _, l := range good {
		if _, n := Scrub(l, false); n != 0 {
			t.Errorf("dropped %q", l)
		}
	}
	if s, n := Scrub("a\n-----BEGIN RSA PRIVATE KEY-----\nMII\n-----END RSA PRIVATE KEY-----\nb", false); n != 3 || s != "a\nb" {
		t.Error(s, n)
	}
	if _, n := Scrub("token = os.environ[\"X1\"]\npassword = getpass()\n", true); n != 0 {
		t.Error("broke a script")
	}
}

func TestLook(t *testing.T) {
	if Look("r_1", 0, nil) != Look("r_1", 0, nil) || Look("r_1", 0, nil) == Look("r_1", 1, nil) || Look("r_1", 1, nil).check() != nil {
		t.Fatal("a look must be stable, valid and change with the turn")
	}
}

// A value that looks like a template stays text.
func TestRenderIsOnePass(t *testing.T) {
	v := map[string]string{"a": "{{key}}", "key": "secret"}
	got, err := Render("x {{a}}", func(k string) (string, bool) { s, ok := v[k]; return s, ok }, nil)
	if err != nil || got != "x {{key}}" {
		t.Fatal(got, err)
	}
}

func TestAutomationsMD(t *testing.T) {
	in := []Automation{{Name: "甲", Prompt: "写：\n```\n## 不是标题\n```", Cron: "0 8 * * *", Missed: "skip"}, {Name: "乙", Prompt: "p", Cron: "5 7 * * 1", Timezone: "Asia/Taipei", Missed: "catch_up"}}
	if out, bad := ReadAutomationsMD(AutomationsMD(in)); bad != 0 || !reflect.DeepEqual(in, out) {
		t.Fatalf("%+v", out)
	}
}

func TestArchiveNamesMustBeDistinct(t *testing.T) {
	for _, other := range []string{"skills/x/skill.md", "skills/x/SKILL.md/child", "skills/x/SKILL.md.", "skills/x/bad\x00name"} {
		z, err := ZipFiles(map[string][]byte{"skills/x/SKILL.md": nil, other: nil})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := ReadZip(z); err == nil {
			t.Error("accepted", other)
		}
	}
}

func TestEmbeddedKeysStayOut(t *testing.T) {
	const key = "sk-abcdefghijklmnop1234"
	files := sample(t, "penny")
	const action = "actions/create_ticket.json"
	files[action] = bytes.ReplaceAll(files[action], []byte("{{conn.key}}"), []byte(key))
	if _, _, _, err := ParseHome(files); err == nil {
		t.Error("imported literal authorization")
	}
	h := Home{Files: map[string][]byte{"skills/x/ref.md": []byte("hello\xff\n" + key + "\n")}}
	for _, out := range []map[string][]byte{h.Folder(false), h.Package(false)} {
		if bytes.Contains(out["skills/x/ref.md"], []byte(key)) {
			t.Error("exported key in non-UTF8 file")
		}
	}
}
