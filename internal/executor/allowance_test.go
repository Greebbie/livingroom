package executor

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// As Codex 0.178.0 answered, without the parts that name somebody. On this
// plan the primary window is the week and there is no other.
const (
	codexAccount = `{"id":2,"result":{"account":{"type":"chatgpt","email":"a@example.com","planType":"prolite","workspaceName":null},"userId":"user-x","requiresOpenaiAuth":true}}`
	codexRead    = `{"id":3,"result":{"ordinaryUsageAllowed":true,"rateLimits":{"limitId":"codex","limitName":null,"normalModelSlug":null,"primary":{"usedPercent":26,"windowDurationMins":10080,"resetsAt":1798849530},"secondary":null,"credits":{"hasCredits":false,"unlimited":false,"balance":"0"},"individualLimit":null,"spendControlReached":false,"planType":"prolite","rateLimitReachedType":null},"rateLimitsByLimitId":{},"rateLimitResetCredits":{"availableCount":0,"credits":[]},"rateLimitUpsell":null}}`
)

func TestCodexIsAskedForItsAllowance(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	// It answers in the order it likes, and stays until its input is closed.
	put := func(account, limits string) {
		script := "#!/bin/sh\nwhile read -r l; do case $l in *'\"id\":3'*) cat <<'E'\n{\"method\":\"account/updated\",\"params\":{}}\n" + limits + "\n" + account + "\nE\n;; esac; done\n"
		if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put(codexAccount, codexRead)
	a, err := ReadAllowance(context.Background(), Codex())
	if err != nil || a.Partial || len(a.Windows) != 1 {
		t.Fatal(a, err)
	}
	if w := a.Windows[0]; w.Minutes != 10080 || *w.Used != 26 || w.ResetsAt.Unix() != 1798849530 || w.Reached {
		t.Fatalf("%+v", w)
	}
	put(`{"id":2,"result":{"account":{"type":"apiKey"},"requiresOpenaiAuth":true}}`, `{"id":3,"error":{"code":-32600,"message":"chatgpt authentication required to read rate limits"}}`)
	if a, err := ReadAllowance(context.Background(), Codex()); err != nil || a.Windows != nil {
		t.Fatal("a key has no allowance", a, err)
	}
	put(codexAccount, `{"id":3,"error":{"code":-32603,"message":"failed to fetch"}}`)
	if _, err := ReadAllowance(context.Background(), Codex()); err == nil {
		t.Fatal("not knowing is not the same as having none")
	}
	if Metered(Claude()) || Metered(OpenCode()) || !Metered(Codex()) {
		t.Fatal("only Codex can be asked")
	}
}

func TestAllowanceDuringARun(t *testing.T) {
	var got []Allowance
	run := func(fn func([]byte, *stream), lines ...string) *stream {
		got = nil
		s := &stream{step: func(string) {}, in: &line{}, allow: func(a Allowance) { got = append(got, a) }}
		for _, l := range lines {
			fn([]byte(l), s)
		}
		return s
	}
	// As Claude Code 2.1.354 sent it.
	const event = `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1798307400,"rateLimitType":"five_hour","overageStatus":"rejected","overageDisabledReason":"org_level_disabled","isUsingOverage":false,"unifiedWindows":{"five_hour":{"utilization":0.28,"resetsAt":1798307400,"status":"allowed"},"seven_day":{"utilization":0.55,"resetsAt":1798484400,"status":"allowed"}},"usageScopes":{"others":{"264d05e766ec":{"utilization":0.47,"resets_at":1798484400,"at_limit":false}}}},"uuid":"u","session_id":"s"}`
	const ended = `{"type":"result","is_error":true,"result":"You've hit your limit"}`
	if s := run(claudeTest, event, ended); s.limited || len(got) != 1 || got[0].Partial || len(got[0].Windows) != 2 {
		t.Fatalf("%+v", got)
	}
	if five, week := got[0].Windows[0], got[0].Windows[1]; five.Minutes != 300 || *five.Used != 28 || week.Minutes != 10080 || *week.Used != 55 || week.ResetsAt.Unix() != 1798484400 || five.Reached {
		t.Fatalf("%+v", got[0])
	}
	// Made up from the same shape: refused, and an older one without the numbers.
	if s := run(claudeTest, strings.NewReplacer(`"status":"allowed","resetsAt":1798307400,"rateLimitType"`, `"status":"rejected","resetsAt":1798307400,"rateLimitType"`, `0.28,"resetsAt":1798307400,"status":"allowed"`, `1,"resetsAt":1798307400,"status":"rejected"`).Replace(event), ended); !s.limited || !got[0].Windows[0].Reached || got[0].Windows[1].Reached {
		t.Fatalf("%+v", got)
	}
	run(claudeTest, `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":1798307400,"rateLimitType":"five_hour"}}`)
	if w := got[0].Windows; !got[0].Partial || len(w) != 1 || w[0].Used != nil || !w[0].Reached || w[0].Minutes != 300 {
		t.Fatalf("no number, so none is shown: %+v", w)
	}
	run(claudeTest, `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":1798307400,"rateLimitType":"seven_day_opus"}}`)
	if w := got[0].Windows; len(w) != 1 || w[0].Minutes != 0 || !w[0].Reached {
		t.Fatalf("the limit of a model is not that of the week: %+v", w)
	}

	c, _ := buildCodex(Job{})
	s := run(c.line, `{"method":"account/rateLimits/updated","params":{"rateLimits":{"limitId":"codex","limitName":null,"primary":{"usedPercent":100,"windowDurationMins":300,"resetsAt":1798307400},"secondary":null,"credits":null,"planType":null}}}`,
		`{"method":"account/rateLimits/updated","params":{"rateLimits":{"limitId":"codex_other","primary":{"usedPercent":1,"windowDurationMins":300}}}}`,
		`{"method":"turn/completed","params":{"turn":{"status":"failed","error":{"message":"You've hit your usage limit.","codexErrorInfo":"usageLimitExceeded","additionalDetails":null}}}}`)
	if len(got) != 1 || !got[0].Partial || !got[0].Windows[0].Reached || !s.limited || s.err == "" {
		t.Fatalf("%+v %+v", got, s)
	}
	c, _ = buildCodex(Job{})
	if s := run(c.line, `{"method":"turn/completed","params":{"turn":{"status":"failed","error":{"message":"x","codexErrorInfo":{"httpConnectionFailed":{"httpStatusCode":500}}}}}}`); s.limited || s.err != "x" {
		t.Fatalf("%+v", s)
	}
}
