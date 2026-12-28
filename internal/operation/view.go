package operation

import (
	"strings"
	"time"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/store"
)

// View is the operation as the API shows it.
type View struct {
	ID          string           `json:"id"`
	ResidentID  string           `json:"resident_id"`
	MessageID   string           `json:"message_id"`
	Name        string           `json:"name"`
	Title       string           `json:"title"`
	Target      string           `json:"target"`
	State       string           `json:"state"`
	Preview     []PreviewRow     `json:"preview"`
	ContentHash string           `json:"content_hash"`
	Reason      string           `json:"reason"`
	Result      *store.Result    `json:"result"`
	Followups   []FollowupView   `json:"followups"`
	Summary     string           `json:"summary"`
	CanRetry    bool             `json:"can_retry"`
	RetryLabel  string           `json:"retry_label"`
	Attempts    int              `json:"attempts"`
	Log         []store.LogEntry `json:"log"`
	CreatedAt   time.Time        `json:"created_at"`
	ConfirmedAt *time.Time       `json:"confirmed_at"`
	FinishedAt  *time.Time       `json:"finished_at"`
}

type FollowupView struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

func Show(o *store.Operation) (*View, error) {
	fz, err := thaw(o)
	if err != nil {
		return nil, err
	}
	w := &View{ID: o.ID, ResidentID: o.ResidentID, MessageID: o.MessageID, Name: o.Name, Title: o.Title, Target: o.Target,
		State: o.State, Preview: fz.preview(), ContentHash: o.Hash, Reason: o.Reason, Result: o.Result, Followups: []FollowupView{},
		Attempts: o.Attempts, Log: o.Log, CreatedAt: o.CreatedAt, ConfirmedAt: o.ConfirmedAt, FinishedAt: o.FinishedAt}
	for _, f := range o.Followups {
		w.Followups = append(w.Followups, FollowupView{f.Name, f.Title, f.State, f.Reason})
	}
	w.Summary = summary(o, fz)
	w.RetryLabel = retryLabel(o, fz)
	w.CanRetry = w.RetryLabel != ""
	return w, nil
}

func followupsOpen(o *store.Operation) bool {
	for _, f := range o.Followups {
		if f.State == Pending || f.State == Running {
			return true
		}
	}
	return false
}

func followupsFailed(o *store.Operation) bool {
	for _, f := range o.Followups {
		if f.State == Failed || f.State == NeedsHuman {
			return true
		}
	}
	return false
}

// needsYou says whether the operation is stuck until the user does something.
func needsYou(o *store.Operation) bool {
	if o.HandledAt != nil {
		return false
	}
	switch o.State {
	case Proposed, Failed, NeedsHuman:
		return true
	case Succeeded:
		return !followupsOpen(o) && followupsFailed(o)
	}
	return false
}

// Settled says whether the operation needs nothing more, so that the resident
// may carry on with its result.
func Settled(o *store.Operation) bool {
	switch o.State {
	case Declined:
		return true
	case Succeeded:
		return !followupsOpen(o)
	case Failed, NeedsHuman:
		return o.HandledAt != nil
	}
	return false
}

func retryLabel(o *store.Operation, fz *frozen) string {
	if o.HandledAt != nil || fz.changed {
		return ""
	}
	switch o.State {
	case Failed, NeedsHuman:
		switch {
		case o.Attempts == 0 || (fz.Action.Verify == nil && o.Outcome == string(rejected)):
			return lang.T("重新提交")
		case fz.Action.Verify != nil && o.State == NeedsHuman:
			return lang.T("重新核实")
		case fz.Action.Verify != nil:
			return lang.T("核实后重新提交")
		}
	case Succeeded:
		if followupsOpen(o) {
			return ""
		}
		for i, f := range o.Followups {
			if f.State == Failed || (f.State == NeedsHuman && fz.Action.Followups[i].Verify != nil) {
				return lang.T("重试：") + f.Title
			}
		}
	}
	return ""
}

func summary(o *store.Operation, fz *frozen) string {
	end := func(s string) string {
		if s == "" || strings.HasSuffix(s, "。") || strings.HasSuffix(s, ".") {
			return s
		}
		return s + lang.T("。")
	}
	out := ""
	switch o.State {
	case Confirmed:
		out = lang.T("已确认，准备提交。")
	case Submitting:
		out = lang.T("正在提交。")
	case Verifying:
		out = lang.T("正在向对方系统核实。")
	case Declined:
		out = lang.T("未提交。")
	case Failed, NeedsHuman:
		out = end(o.Reason)
	case Succeeded:
		if o.Result == nil || o.Result.ID == "" {
			out = lang.T("对方系统已接收，但未提供可核实的编号。")
		} else if done, err := pack.Render(fz.Action.Done, fz.vars("").with(o.Result).plain, nil); err == nil && done != "" {
			out = end(done)
		} else {
			out = lang.Sprintf("%s：%s。", o.Title, o.Result.ID)
		}
		for i, f := range o.Followups {
			switch f.State {
			case Failed, NeedsHuman:
				t := ""
				if !fz.changed {
					t = fz.Action.Followups[i].FailedText
				}
				if t == "" {
					t = lang.Sprintf("“%s”未完成", f.Title)
				}
				out += lang.Gap() + end(t)
			case Pending, Running:
				out += lang.Gap() + lang.Sprintf("后续步骤进行中：%s。", f.Title)
			}
		}
	}
	if o.HandledAt != nil {
		out += lang.Gap() + lang.T("已手动处理。")
	}
	return out
}

// Outcome is the sentence handed to the resident's continuation run.
func Outcome(o *store.Operation) string {
	fz, err := thaw(o)
	if err != nil {
		return ""
	}
	if o.State == Declined {
		return lang.T("未获确认，未提交。")
	}
	s := summary(o, fz)
	if o.Result != nil && o.Result.URL != "" {
		s += lang.Gap() + lang.T("链接：") + o.Result.URL
	}
	return s
}

// mirror copies the operation onto its message in the same transaction.
func mirror(tx *store.Tx, o *store.Operation) error {
	fz, err := thaw(o)
	if err != nil {
		return err
	}
	need := needsYou(o)
	var actions []store.MessageAction
	if o.State == Proposed {
		yes, no := fz.Action.ConfirmLabel, fz.Action.DeclineLabel
		if yes == "" {
			yes = lang.T("确认")
		}
		if no == "" {
			no = lang.T("不执行")
		}
		actions = []store.MessageAction{{Key: "confirm", Label: yes, Style: "primary"}, {Key: "decline", Label: no, Style: "secondary"}}
	} else if need {
		if l := retryLabel(o, fz); l != "" {
			actions = append(actions, store.MessageAction{Key: "retry", Label: l, Style: "primary"})
		}
		actions = append(actions, store.MessageAction{Key: "handled", Label: lang.T("自行处理"), Style: "secondary"})
	}
	if need || !Settled(o) {
		return tx.SyncOperationMessage(o.MessageID, need, actions, nil, "")
	}
	at := o.FinishedAt
	if o.HandledAt != nil {
		at = o.HandledAt
	}
	return tx.SyncOperationMessage(o.MessageID, false, nil, at, summary(o, fz))
}
