package executor

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
)

// How much of a subscription is left, as far as its CLI says. We ask the CLI or
// listen to it; nothing here has ever seen a login.

// Window is one of the limits of a subscription.
type Window struct {
	Minutes  int        `json:"minutes"` // how long it is, 0 if that is not said
	Used     *int       `json:"used"`    // percent, nil if that is not said
	ResetsAt *time.Time `json:"resets_at"`
	Reached  bool       `json:"reached"`
}

// Allowance is what a CLI said about them. Partial means that windows it does
// not mention may still be there.
type Allowance struct {
	Windows []Window
	Partial bool
}

// Limited is how a run fails when the subscription is used up.
type Limited struct{ Message string }

func (l *Limited) Error() string { return l.Message }

// Metered says whether e can be asked at any time. Claude Code only tells
// during a run.
func Metered(e Executor) bool {
	c, ok := e.(*cli)
	return ok && c.meter != nil
}

// ReadAllowance asks. No windows and no error is: this login has no such limits.
func ReadAllowance(ctx context.Context, e Executor) (Allowance, error) {
	if !Metered(e) {
		return Allowance{}, nil
	}
	c := e.(*cli)
	ctx, cancel := context.WithTimeout(ctx, askTime)
	defer cancel()
	bin, err := c.find(ctx)
	if err != nil {
		return Allowance{}, err
	}
	return c.meter(func(stdin string, args ...string) (string, error) { return c.ask(ctx, bin, stdin, args...) })
}

func window(minutes int, used *float64, resets int64, reached bool) Window {
	w := Window{Minutes: minutes, Reached: reached}
	if used != nil {
		// Rounded down, so that 99.6 does not read as used up while it is not.
		p := int(math.Floor(min(max(*used, 0), 100) + 1e-6))
		w.Used, w.Reached = &p, reached || p >= 100
	}
	if resets > 0 {
		t := time.Unix(resets, 0)
		w.ResetsAt = &t
	}
	return w
}

// ---- Codex ----

type codexWindow struct {
	Used    float64 `json:"usedPercent"`
	Minutes int     `json:"windowDurationMins"`
	Resets  int64   `json:"resetsAt"`
}

// codexLimits is RateLimitSnapshot of the app-server protocol. Which window is
// the primary one depends on the plan: with some, it is the week.
type codexLimits struct {
	ID        string       `json:"limitId"`
	Primary   *codexWindow `json:"primary"`
	Secondary *codexWindow `json:"secondary"`
}

func (l codexLimits) windows() (out []Window) {
	for _, w := range []*codexWindow{l.Primary, l.Secondary} {
		if w != nil {
			out = append(out, window(w.Minutes, &w.Used, w.Resets, false))
		}
	}
	return
}

// meterCodex asks what kind of login there is, and then for its limits. A key
// is paid by use and has none.
func meterCodex(ask asker) (a Allowance, err error) {
	out, err := ask(`{"id":1,"method":"initialize","params":{"clientInfo":{"name":"livingroom","version":"1"}}}
{"method":"initialized"}
{"id":2,"method":"account/read","params":{}}
{"id":3,"method":"account/rateLimits/read"}
`, "app-server")
	if err != nil {
		return a, err
	}
	kind := ""
	for l := range strings.Lines(out) {
		var v struct {
			ID    int `json:"id"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Result struct {
				Account *struct {
					Type string `json:"type"`
				} `json:"account"`
				Limits codexLimits `json:"rateLimits"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(l), &v) != nil {
			continue
		}
		switch {
		case v.ID == 2 && v.Result.Account != nil:
			kind = v.Result.Account.Type
		case v.ID == 3 && v.Error != nil:
			err = errors.New(clip(v.Error.Message, 400))
		case v.ID == 3:
			a.Windows = v.Result.Limits.windows()
		}
	}
	if kind != "chatgpt" { // the answers come in any order
		return Allowance{}, nil
	}
	return a, err
}

// ---- Claude Code ----

// claudeLimits is the rate_limit_info of a rate_limit_event, as 2.1.354 sends it
// once per run with a subscription login.
type claudeLimits struct {
	Status  string `json:"status"` // allowed, allowed_warning, rejected
	Type    string `json:"rateLimitType"`
	Resets  int64  `json:"resetsAt"`
	Overage bool   `json:"isUsingOverage"`
	Windows map[string]struct {
		Used   *float64 `json:"utilization"` // of 1
		Resets int64    `json:"resetsAt"`
		Status string   `json:"status"`
	} `json:"unifiedWindows"`
}

var claudeWindows = []struct {
	name    string
	minutes int
}{{"five_hour", 5 * 60}, {"seven_day", 7 * 24 * 60}}

func (l claudeLimits) rejected() bool { return l.Status == "rejected" && !l.Overage }

func (l claudeLimits) allowance() Allowance {
	a := Allowance{Partial: len(l.Windows) == 0}
	told := false
	for _, w := range claudeWindows {
		if x, ok := l.Windows[w.name]; ok {
			var used *float64
			if x.Used != nil {
				p := *x.Used * 100
				used = &p
			}
			a.Windows = append(a.Windows, window(w.minutes, used, x.Resets, x.Status == "rejected"))
			told = told || w.name == l.Type
		} else if len(l.Windows) == 0 && w.name == l.Type {
			a.Windows = append(a.Windows, window(w.minutes, nil, l.Resets, l.Status == "rejected"))
			told = true
		}
	}
	if !told && l.Status == "rejected" { // a limit of one model, for instance
		a.Windows = append(a.Windows, window(0, nil, l.Resets, true))
	}
	return a
}
