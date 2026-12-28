package host

import (
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/operation"
	"github.com/Greebbie/livingroom/internal/store"
)

// fill adds the operation cards.
func (h *Host) fill(tx *store.Tx, ms ...*store.Message) error {
	for _, m := range ms {
		if m.OperationID == "" {
			continue
		}
		o, err := tx.Operation(m.OperationID)
		if err != nil {
			return err
		}
		if m.Operation, err = operation.Show(o); err != nil {
			return err
		}
	}
	return nil
}

func (h *Host) Messages(f store.MessageFilter) (ms []*store.Message, box Mailbox, err error) {
	switch f.Status {
	case "", "all", "waiting", "unread":
	default:
		return nil, box, bad("status 只能为 waiting、unread 或 all。")
	}
	if f.Limit <= 0 {
		f.Limit = 100
	}
	f.Limit = min(f.Limit, 200)
	f.User = f.ResidentID != ""
	err = h.st.Do(func(tx *store.Tx) error {
		if ms, err = tx.Messages(f); err != nil {
			return err
		}
		c, err := tx.Count("")
		if err != nil {
			return err
		}
		box = Mailbox{c.Unread, c.Waiting}
		return h.fill(tx, ms...)
	})
	return
}

func (h *Host) message(id string) (m *store.Message, err error) {
	err = h.st.Do(func(tx *store.Tx) error {
		if m, err = tx.Message(id); err != nil {
			return or404(err, "这条消息")
		}
		return h.fill(tx, m)
	})
	return
}

func (h *Host) Read(id string) (*store.Message, error) {
	if err := h.st.Do(func(tx *store.Tx) error { return tx.ReadMessage(id, h.clk.Now()) }); err != nil {
		return nil, err
	}
	m, err := h.message(id)
	if err == nil {
		h.changed("message", id, m.ResidentID)
	}
	return m, err
}

// Act presses a button on a message. A decided message stays as it is. An "open"
// button decides nothing: it only names the delivery to show.
func (h *Host) Act(id, key, text string) (_ *store.Message, _ *store.Run, opened string, _ error) {
	m, err := h.message(id)
	if err != nil {
		return nil, nil, "", err
	}
	if m.OperationID != "" {
		m, err = h.actOperation(m, key)
		return m, nil, "", err
	}
	if m.ResolvedAt != nil {
		return m, nil, "", nil
	}
	if m.Kind == "permission" || m.Kind == "budget" {
		if m.Kind == "budget" {
			err = h.actBudget(m, key, text)
		} else {
			err = h.actPermission(m, key)
		}
		if err == nil {
			m, err = h.message(id)
		}
		return m, nil, "", err
	}
	var a *store.MessageAction
	for i := range m.Actions {
		if m.Actions[i].Key == key {
			a = &m.Actions[i]
		}
	}
	if a == nil {
		return nil, nil, "", notFound("这个按钮")
	}
	if a.Open {
		m, err = h.Read(id)
		if err != nil {
			return nil, nil, "", err
		}
		return m, nil, m.DeliveryID, nil
	}
	resolution := a.Label
	if a.Input {
		if resolution = strings.TrimSpace(text); resolution == "" {
			return nil, nil, "", bad("请先输入内容。")
		}
		if utf8.RuneCountInString(resolution) > 8000 {
			return nil, nil, "", bad("内容过长，最多 8000 字。")
		}
	}
	var run *store.Run
	err = h.st.Do(func(tx *store.Tx) error {
		run = nil
		r, err := tx.Resident(m.ResidentID)
		if err != nil {
			return err
		}
		if m.Kind == "delivery" || key == "rerun" { // before the button is used up
			if err := h.afford(tx, r); err != nil {
				return err
			}
		}
		first, err := tx.Resolve(id, resolution, h.clk.Now())
		if err != nil || !first {
			return err
		}
		switch {
		case m.Kind == "delivery":
			brief := lang.Sprintf("你交付过《%s》（摘要：%s）。用户在上面点了“%s”。照这个意思接着做。", m.Title, m.Body, a.Label)
			run = h.newRun(r, "chat", "", h.withDelivery(brief, m), "chat")
		case m.Kind == "failure" && key == "rerun":
			old, err := tx.Run(m.RunID)
			if err != nil {
				return err
			}
			run = h.newRun(r, "rerun", old.Name, old.Brief, old.Scene)
		default:
			return nil
		}
		return tx.AddRun(run)
	})
	if err != nil {
		return nil, nil, "", err
	}
	h.changed("message", id, m.ResidentID)
	if run != nil {
		if run, err = h.queued(run); err != nil {
			return nil, nil, "", err
		}
	}
	if m.Kind == "ask" {
		h.maybeContinue(m.RunID)
	}
	m, err = h.message(id)
	return m, run, "", err
}

func (h *Host) actOperation(m *store.Message, key string) (*store.Message, error) {
	do := map[string]func(string) (*store.Operation, error){
		"confirm": h.ops.Confirm, "decline": h.ops.Decline, "retry": h.ops.Retry, "handled": h.ops.Handled}[key]
	if do == nil {
		return nil, notFound("这个按钮")
	}
	if _, err := do(m.OperationID); err != nil {
		return nil, opError(err)
	}
	return h.message(m.ID)
}

func opError(err error) error {
	if errors.Is(err, operation.ErrCannotRetry) {
		return conflict("%s", err)
	}
	return or404(err, "这个操作")
}

// Operation shows or changes an operation; do is "", confirm, decline or retry.
func (h *Host) Operation(id, do string) (*operation.View, error) {
	var o *store.Operation
	var err error
	switch do {
	case "":
		err = h.st.Do(func(tx *store.Tx) (err error) { o, err = tx.Operation(id); return })
	case "confirm":
		o, err = h.ops.Confirm(id)
	case "decline":
		o, err = h.ops.Decline(id)
	case "retry":
		o, err = h.ops.Retry(id)
	}
	if err != nil {
		return nil, opError(err)
	}
	return operation.Show(o)
}

// Chat is the user talking to a resident, possibly about a message.
func (h *Host) Chat(id, text, about string) (*store.Message, *store.Run, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil, bad("请先输入内容。")
	}
	if utf8.RuneCountInString(text) > 8000 {
		return nil, nil, bad("内容过长，最多 8000 字。")
	}
	var run *store.Run
	msg := &store.Message{ID: store.NewID("m"), ResidentID: id, Kind: "user", Body: text, ContextMessageID: about}
	err := h.st.Do(func(tx *store.Tx) error {
		r, err := tx.Resident(id)
		if err != nil {
			return or404(err, "这位居民")
		}
		if err := h.afford(tx, r); err != nil {
			return err
		}
		brief := lang.T("用户对你说：\n\n") + quote(text) + lang.T("\n\n先回应用户。要长期记住的，写进 MEMORY.md 或 memory/。")
		if about != "" {
			m, err := tx.Message(about)
			if err != nil {
				return or404(err, "那条消息")
			}
			if m.ResidentID != id {
				return notFound("那条消息")
			}
			brief += h.withDelivery(lang.Sprintf("\n\n用户说的是关于这条消息：%s\n%s", m.Title, m.Body), m)
		}
		now := h.clk.Now()
		run = h.newRun(r, "chat", "", brief, "chat")
		msg.RunID, msg.CreatedAt, msg.ReadAt = run.ID, now, &now
		if _, err := tx.AddMessage(msg); err != nil {
			return err
		}
		return tx.AddRun(run)
	})
	if err != nil {
		return nil, nil, err
	}
	h.changed("message", msg.ID, id)
	if run, err = h.queued(run); err != nil {
		return nil, nil, err
	}
	msg, err = h.message(msg.ID)
	return msg, run, err
}

// withDelivery appends the delivered text itself, since each run starts fresh.
func (h *Host) withDelivery(brief string, m *store.Message) string {
	if m.Delivery == nil || !isText(m.Delivery.Mime) {
		return brief
	}
	f, err := h.OpenDelivery(m.Delivery)
	if err != nil {
		return brief
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return brief
	}
	s := strings.ToValidUTF8(string(b), "")
	if r := []rune(s); len(r) > 20000 {
		s = string(r[:20000]) + lang.T("\n（后面省略）")
	}
	return brief + lang.T("\n\n那份成果的全文：\n\n") + quote(s)
}

func (h *Host) Delivery(id string) (d *store.Delivery, err error) {
	err = h.st.Do(func(tx *store.Tx) (err error) { d, err = tx.Delivery(id); return })
	return d, or404(err, "这份成果")
}

// OpenDelivery opens the file as it is now. The one in the owner's folder is the
// one that lives on: a ticket's link is added there, and so is what the owner
// writes. Without it, it is the copy in the resident's home, where links may
// have been left, so that is opened without following any that lead outside.
func (h *Host) OpenDelivery(d *store.Delivery) (*os.File, error) {
	if d.SavedTo != "" {
		if st, err := os.Lstat(d.SavedTo); err == nil && st.Mode().IsRegular() && st.Size() <= maxDelivery {
			if f, err := os.Open(d.SavedTo); err == nil {
				return f, nil
			}
		}
	}
	root, err := h.openHomeOf(d.ResidentID)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(deliveryFile(d))
	if err != nil {
		return nil, notFound("成果文件")
	}
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, notFound("成果文件")
	}
	return f, nil
}

// DeliveryText is the content for reading in place; nil if it is not text.
func (h *Host) DeliveryText(d *store.Delivery) (*string, error) {
	if !isText(d.Mime) || d.Size > 1<<20 {
		return nil, nil
	}
	f, err := h.OpenDelivery(d)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 2<<20))
	if err != nil {
		return nil, notFound("成果文件")
	}
	s := strings.ToValidUTF8(string(b), "")
	return &s, nil
}
