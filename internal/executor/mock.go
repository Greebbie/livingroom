package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Mock plays a scenario file instead of calling a model. It writes the same
// files a real agent would, so everything after it is the real path. It is for
// automated tests and is offered nowhere.
type Mock struct{}

// Scenario is a list of beats, each doing the fields it has, in this order.
type Scenario struct {
	Beats   []Beat `json:"beats"`
	Say     string `json:"say"`     // closing words
	Trouble string `json:"trouble"` // see Result
	// What it says about the subscription, and whether a failure is because of it.
	Allowance *Allowance `json:"allowance"`
	Limited   bool       `json:"limited"`
	Usage     *struct {
		Cost   float64 `json:"cost"` // absent or 0: tokens only
		Kind   string  `json:"kind"` // "estimated": the CLI worked cost out itself
		In     int64   `json:"in"`
		Out    int64   `json:"out"`
		Cached int64   `json:"cached"`
		Model  string  `json:"model"`
	} `json:"usage"`
}

type Beat struct {
	Step    string          `json:"step,omitempty"`
	WaitMS  int             `json:"wait_ms,omitempty"`
	Write   string          `json:"write,omitempty"` // path inside the home
	Content string          `json:"content,omitempty"`
	Outbox  json.RawMessage `json:"outbox,omitempty"`
	Ask     *MockAsk        `json:"ask,omitempty"` // needs approval, unless the mode says otherwise
	Fail    string          `json:"fail,omitempty"`
}

// MockAsk is a permission request. After "no" the rest of the scenario is
// left out and a note says where it stopped.
type MockAsk struct {
	Command string `json:"command"`
	Edit    string `json:"edit,omitempty"`   // a file it would change instead
	Insist  bool   `json:"insist,omitempty"` // asks a second time after a no
}

func (Mock) Name() string      { return "mock" }
func (Mock) Title() string     { return "剧本" }
func (Mock) Available() bool   { return true }
func (Mock) Models() []string  { return []string{} }
func (Mock) Efforts() []string { return []string{} }
func (Mock) Run(ctx context.Context, job Job) (res Result, err error) {
	b, err := os.ReadFile(job.Scenario)
	if errors.Is(err, os.ErrNotExist) {
		return Result{Text: "剧本里没有给这件事准备内容。"}, nil
	}
	if err != nil {
		return res, err
	}
	var sc Scenario
	if err := json.Unmarshal(b, &sc); err != nil {
		return res, fmt.Errorf("剧本读不懂：%w", err)
	}
	if u := sc.Usage; u != nil {
		res.Usage = Usage{Cost: u.Cost, Priced: u.Cost > 0 && u.Kind != "estimated", In: u.In, Out: u.Out, Cached: u.Cached, Model: u.Model}
		if u.Model == "" {
			res.Usage.Model = job.Conn.Model
		}
	}
	if sc.Allowance != nil && job.Allowance != nil {
		job.Allowance(*sc.Allowance)
	}
	root, err := os.OpenRoot(job.Dir)
	if err != nil {
		return res, err
	}
	defer root.Close()
	for i, bt := range sc.Beats {
		if bt.Step != "" {
			job.Step(bt.Step)
		}
		if bt.WaitMS > 0 {
			select {
			case <-time.After(time.Duration(bt.WaitMS) * time.Millisecond):
			case <-ctx.Done():
				return res, ctx.Err()
			}
		}
		if q := bt.Ask; q != nil {
			r := Request{Tool: "Bash", Title: "运行命令", Detail: q.Command, Key: q.Command, Act: Command}
			if q.Edit != "" {
				r = Request{Tool: "Write", Title: "写入 " + base(q.Edit), Detail: q.Edit, Key: q.Edit, Act: Edit, Paths: []string{q.Edit}}
			}
			a, err := job.Ask(ctx, r)
			if err == nil && !a.Allow && q.Insist {
				a, err = job.Ask(ctx, r)
			}
			if err != nil {
				return res, err
			}
			if !a.Allow {
				res.Text = "已停在此步骤：" + q.Command + "。由于未获批准，我没有执行后续步骤。"
				return res, nil
			}
		}
		if bt.Write != "" {
			if err := root.MkdirAll(filepath.Dir(filepath.FromSlash(bt.Write)), 0o755); err != nil {
				return res, err
			}
			if err := root.WriteFile(filepath.FromSlash(bt.Write), []byte(bt.Content), 0o644); err != nil {
				return res, err
			}
		}
		if len(bt.Outbox) > 0 {
			if err := root.WriteFile(filepath.Join("outbox", fmt.Sprintf("%02d.json", i)), bt.Outbox, 0o644); err != nil {
				return res, err
			}
		}
		if bt.Fail != "" {
			if sc.Limited {
				return res, &Limited{bt.Fail}
			}
			return res, errors.New(bt.Fail)
		}
	}
	res.Text, res.Trouble = sc.Say, sc.Trouble
	return res, ctx.Err()
}
