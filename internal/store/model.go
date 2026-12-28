package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Greebbie/livingroom/internal/pack"
)

// ---- residents ----

// Origin is what a resident came with and takes along again when exported.
type Origin struct {
	ID         string         `json:"id"`
	Services   []pack.Service `json:"services"`
	Blanks     []pack.Blank   `json:"blanks"`
	Role       string         `json:"role"`
	Connection *pack.Endpoint `json:"connection"`
	Permission string         `json:"permission,omitempty"` // what the maker suggested, not what the owner chose
	Reason     string         `json:"permission_reason,omitempty"`
}

// Resident is one row. Agent, Model, Effort and ConnectionID are the model
// setting; ConnectionID "" means the login of this machine.
type Resident struct {
	ID, Dir, Name                      string
	Appearance                         pack.Appearance
	Look                               int // how often the appearance was re-rolled
	Agent, Model, Effort, ConnectionID string
	DeliveryDir, Source                string
	Actions                            []pack.Action
	Tools                              []pack.Tool
	Origin                             Origin
	Resting                            bool
	RestUntil                          *time.Time
	MovedInAt                          time.Time
	Permission                         string // see internal/executor/policy.go
	OnDisk                             bool   // automations, tools and actions are in the home, and that is where they count
	Budget                             int64  // per month, in millionths of a dollar; 0 is no cap
	Notify                             Notify
}

// Notify says which system notifications the owner wants about a resident.
type Notify struct {
	NeedsPermission bool `json:"needs_permission"`
	TaskComplete    bool `json:"task_complete"`
	CouldNotFinish  bool `json:"could_not_finish"`
}

// RestsAt says whether t falls inside the resident's current rest.
func (r *Resident) RestsAt(t time.Time) bool {
	return r.Resting && (r.RestUntil == nil || t.Before(*r.RestUntil))
}

// Action finds one of the resident's operations.
func (r *Resident) Action(name string) *pack.Action {
	for i := range r.Actions {
		if r.Actions[i].Name == name {
			return &r.Actions[i]
		}
	}
	return nil
}

const residentCols = `id,dir,name,appearance,look,agent,model,effort,connection_id,delivery_dir,source,actions,tools,origin,resting,rest_until,moved_in_at,permission,on_disk,budget,notify`

func scanResident(s scanner) (*Resident, error) {
	var r Resident
	var ap, ac, tl, or, no string
	var until, moved int64
	if err := s.Scan(&r.ID, &r.Dir, &r.Name, &ap, &r.Look, &r.Agent, &r.Model, &r.Effort, &r.ConnectionID, &r.DeliveryDir, &r.Source, &ac, &tl, &or, &r.Resting, &until, &moved, &r.Permission, &r.OnDisk, &r.Budget, &no); err != nil {
		return nil, err
	}
	r.RestUntil, r.MovedInAt = at(until), time.UnixMilli(moved)
	for _, f := range []struct {
		text string
		to   any
	}{{ap, &r.Appearance}, {ac, &r.Actions}, {tl, &r.Tools}, {or, &r.Origin}, {no, &r.Notify}} {
		if err := json.Unmarshal([]byte(f.text), f.to); err != nil {
			return nil, err
		}
	}
	return &r, nil
}

func (r *Resident) values() []any {
	return []any{r.ID, r.Dir, r.Name, js(r.Appearance), r.Look, r.Agent, r.Model, r.Effort, r.ConnectionID, r.DeliveryDir, r.Source,
		js(r.Actions), js(r.Tools), js(r.Origin), r.Resting, ms(r.RestUntil), r.MovedInAt.UnixMilli(),
		r.Permission, r.OnDisk, r.Budget, js(r.Notify)}
}

func (tx *Tx) AddResident(r *Resident) error {
	_, err := tx.Exec(`INSERT INTO residents(`+residentCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, r.values()...)
	return err
}

func (tx *Tx) SaveResident(r *Resident) error {
	_, err := tx.Exec(`UPDATE residents SET (`+residentCols+`)=(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) WHERE id=?`, append(r.values(), r.ID)...)
	return err
}

func (tx *Tx) Residents() ([]*Resident, error) {
	return list(tx, scanResident, `SELECT `+residentCols+` FROM residents ORDER BY seq`)
}

func (tx *Tx) Resident(id string) (*Resident, error) {
	r, err := scanResident(tx.QueryRow(`SELECT `+residentCols+` FROM residents WHERE id=?`, id))
	return r, one(err)
}

func (tx *Tx) DeleteResident(id string) error {
	if _, err := tx.Exec(`DELETE FROM slots WHERE automation_id IN (SELECT id FROM automations WHERE resident_id=?)`, id); err != nil {
		return err
	}
	for _, t := range []string{"automations", "runs", "messages", "operations", "deliveries", "services", "approvals"} {
		if _, err := tx.Exec(`DELETE FROM `+t+` WHERE resident_id=?`, id); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`DELETE FROM residents WHERE id=?`, id)
	return err
}

// ---- connections and services ----

// Connection is a model endpoint any resident can use. Its key is in secrets.json.
type Connection struct {
	ID, Name, BaseURL string
	Prices            map[string]Price // by model, as the owner entered them; "*" is any other
	UsedBy            int
}

// Price is in dollars per million tokens. Cached 0 means the same as In.
type Price struct {
	In     float64 `json:"in"`
	Out    float64 `json:"out"`
	Cached float64 `json:"cached,omitempty"`
}

const connectionQuery = `SELECT id,name,base_url,prices,(SELECT count(*) FROM residents WHERE connection_id=c.id) FROM connections c `

func scanConnection(s scanner) (*Connection, error) {
	var c Connection
	var prices string
	if err := s.Scan(&c.ID, &c.Name, &c.BaseURL, &prices, &c.UsedBy); err != nil {
		return nil, err
	}
	return &c, json.Unmarshal([]byte(prices), &c.Prices)
}

func (tx *Tx) Connections() ([]*Connection, error) {
	return list(tx, scanConnection, connectionQuery+`ORDER BY seq`)
}

func (tx *Tx) Connection(id string) (*Connection, error) {
	c, err := scanConnection(tx.QueryRow(connectionQuery+`WHERE id=?`, id))
	return c, one(err)
}

func (tx *Tx) SaveConnection(c *Connection) error {
	if c.Prices == nil {
		c.Prices = map[string]Price{}
	}
	_, err := tx.Exec(`INSERT INTO connections(id,name,base_url,prices) VALUES(?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name,base_url=excluded.base_url,prices=excluded.prices`, c.ID, c.Name, c.BaseURL, js(c.Prices))
	return err
}

func (tx *Tx) DeleteConnection(id string) error {
	_, err := tx.Exec(`DELETE FROM connections WHERE id=?`, id)
	return err
}

// ServiceURL is where one of a resident's outside systems is; "" if not set yet.
func (tx *Tx) ServiceURL(residentID, name string) (u string, err error) {
	err = tx.QueryRow(`SELECT base_url FROM services WHERE resident_id=? AND name=?`, residentID, name).Scan(&u)
	if one(err) == ErrNotFound {
		return "", nil
	}
	return u, err
}

func (tx *Tx) SaveService(residentID, name, baseURL string) error {
	_, err := tx.Exec(`INSERT INTO services VALUES(?,?,?) ON CONFLICT DO UPDATE SET base_url=excluded.base_url`, residentID, name, baseURL)
	return err
}

// ---- automations and slots ----

type Automation struct {
	ID, ResidentID, Name, Prompt, Cron, Timezone, Missed string
	OnFolder, OnMatch                                    string // instead of Cron: a new file here; Cursor zero means the files that lie there are not known yet
	Key                                                  string // its id in the package it came from
	Enabled                                              bool
	Cursor                                               time.Time // slots up to here have been dealt with
}

const automationCols = `id,resident_id,key,name,prompt,cron,timezone,missed,enabled,cursor_at,on_folder,on_match`

func scanAutomation(s scanner) (*Automation, error) {
	var c Automation
	var cur int64
	err := s.Scan(&c.ID, &c.ResidentID, &c.Key, &c.Name, &c.Prompt, &c.Cron, &c.Timezone, &c.Missed, &c.Enabled, &cur, &c.OnFolder, &c.OnMatch)
	if cur != 0 {
		c.Cursor = time.UnixMilli(cur)
	}
	return &c, err
}

func (tx *Tx) AddAutomation(c *Automation) error {
	_, err := tx.Exec(`INSERT INTO automations(`+automationCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, c.ID, c.ResidentID, c.Key, c.Name, c.Prompt, c.Cron, c.Timezone, c.Missed, c.Enabled, ms(&c.Cursor), c.OnFolder, c.OnMatch)
	return err
}

func (tx *Tx) SaveAutomation(c *Automation) error {
	_, err := tx.Exec(`UPDATE automations SET name=?,prompt=?,cron=?,timezone=?,missed=?,enabled=?,cursor_at=?,on_folder=?,on_match=? WHERE id=?`, c.Name, c.Prompt, c.Cron, c.Timezone, c.Missed, c.Enabled, ms(&c.Cursor), c.OnFolder, c.OnMatch, c.ID)
	return err
}

func (tx *Tx) DeleteAutomation(id string) error {
	if _, err := tx.Exec(`DELETE FROM slots WHERE automation_id=?`, id); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM automations WHERE id=?`, id)
	return err
}

func (tx *Tx) Automations(residentID string) ([]*Automation, error) {
	return list(tx, scanAutomation, `SELECT `+automationCols+` FROM automations WHERE resident_id=? ORDER BY seq`, residentID)
}

// Watching are the automations that are on and wait for a file.
func (tx *Tx) Watching() ([]*Automation, error) {
	return list(tx, scanAutomation, `SELECT `+automationCols+` FROM automations WHERE enabled=1 AND on_folder!='' ORDER BY seq`)
}

func (tx *Tx) Automation(id string) (*Automation, error) {
	c, err := scanAutomation(tx.QueryRow(`SELECT `+automationCols+` FROM automations WHERE id=?`, id))
	return c, one(err)
}

// Slot states.
const (
	SlotFired     = "fired"
	SlotPostponed = "postponed"
	SlotSkipped   = "skipped"  // the user said skip
	SlotRested    = "rested"   // fell inside a rest
	SlotMissed    = "missed"   // machine was asleep, not made up for
	SlotBudget    = "budget"   // the month's budget was used up
	SlotKnown     = "known"    // a file that was there before the automation was switched on
	SlotReplaced  = "replaced" // the time was changed before a postponed slot came
)

type Slot struct {
	Key, State string
	Due        time.Time
}

func scanSlot(s scanner) (Slot, error) {
	var v Slot
	var due int64
	err := s.Scan(&v.Key, &v.State, &due)
	v.Due = time.UnixMilli(due)
	return v, err
}

// Slots returns every recorded slot from the given key on.
func (tx *Tx) Slots(automationID, fromKey string) ([]Slot, error) {
	return list(tx, scanSlot, `SELECT slot,state,due_at FROM slots WHERE automation_id=? AND slot>=? ORDER BY slot`, automationID, fromKey)
}

func (tx *Tx) Postponed(automationID string) ([]Slot, error) {
	return list(tx, scanSlot, `SELECT slot,state,due_at FROM slots WHERE automation_id=? AND state='postponed' ORDER BY due_at`, automationID)
}

// SlotOf is the recorded slot with this key, if there is one.
func (tx *Tx) SlotOf(automationID, key string) (Slot, bool, error) {
	l, err := list(tx, scanSlot, `SELECT slot,state,due_at FROM slots WHERE automation_id=? AND slot=?`, automationID, key)
	if err != nil || len(l) == 0 {
		return Slot{}, false, err
	}
	return l[0], true, nil
}

// FiredBefore says whether a slot that begins with prefix has had its run.
func (tx *Tx) FiredBefore(automationID, prefix string) (ok bool, err error) {
	err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM slots WHERE automation_id=? AND state='fired' AND substr(slot,1,length(?))=?)`, automationID, prefix, prefix).Scan(&ok)
	return
}

// ClaimSlot records what happens to a slot. A postponed slot can still be
// claimed; any other recorded slot is final and the claim fails.
func (tx *Tx) ClaimSlot(automationID string, s Slot) (bool, error) {
	return tx.changed(`INSERT INTO slots VALUES(?,?,?,?) ON CONFLICT DO UPDATE SET state=excluded.state,due_at=excluded.due_at WHERE state='postponed'`,
		automationID, s.Key, s.State, s.Due.UnixMilli())
}

// ---- runs ----

const (
	RunQueued      = "queued"
	RunRunning     = "running"
	RunWaiting     = "waiting"
	RunDone        = "done"
	RunEmpty       = "empty" // ended well, but a result was expected and there is none
	RunFailed      = "failed"
	RunInterrupted = "interrupted"
)

type Run struct {
	ID           string     `json:"id"`
	ResidentID   string     `json:"resident_id"`
	Kind         string     `json:"kind"`
	Name         string     `json:"name"` // the automation's name, "" for a chat
	Status       string     `json:"status"`
	Step         string     `json:"step"`
	Reason       string     `json:"reason"`
	AutomationID string     `json:"automation_id"`
	Slot         string     `json:"slot"`
	CreatedAt    time.Time  `json:"created_at"`
	StartedAt    *time.Time `json:"started_at"`
	EndedAt      *time.Time `json:"ended_at"`
	Cost         *RunCost   `json:"cost"` // nil if nothing is known

	Brief       string `json:"-"` // what this run is asked to do, fixed when it is queued
	Scene       string `json:"-"` // which scenario the offline executor plays
	ContinuedBy string `json:"-"`
	Session     string `json:"-"` // the CLI's conversation, for going on after a restart
	FromRun     string `json:"-"` // the run whose conversation and approvals this one takes over
	Spoke       bool   `json:"-"` // it sent a note of its own; not stored, known while it runs
}

// RunCost is what a run used. USD is nil when nobody knows the price of the model.
type RunCost struct {
	USD       *float64 `json:"usd"`
	Estimated bool     `json:"estimated"`
	In        int64    `json:"tokens_in"`
	Out       int64    `json:"tokens_out"`
	Cached    int64    `json:"tokens_cached"` // part of In
}

// Kinds of cost.
const (
	CostReported  = "reported"
	CostEstimated = "estimated"
)

const runCols = `id,resident_id,kind,name,status,reason,automation_id,slot,created_at,started_at,ended_at,brief,scene,continued_by,session,from_run,cost,cost_kind,tokens_in,tokens_out,tokens_cached`

func scanRun(s scanner) (*Run, error) {
	var r Run
	var c, st, en, cost, in, out, cached int64
	var kind string
	err := s.Scan(&r.ID, &r.ResidentID, &r.Kind, &r.Name, &r.Status, &r.Reason, &r.AutomationID, &r.Slot, &c, &st, &en, &r.Brief, &r.Scene, &r.ContinuedBy, &r.Session, &r.FromRun, &cost, &kind, &in, &out, &cached)
	if kind != "" || in > 0 || out > 0 {
		r.Cost = &RunCost{Estimated: kind == CostEstimated, In: in, Out: out, Cached: cached}
		if kind != "" {
			usd := float64(cost) / 1e6
			r.Cost.USD = &usd
		}
	}
	r.CreatedAt, r.StartedAt, r.EndedAt = time.UnixMilli(c), at(st), at(en)
	return &r, err
}

func (tx *Tx) AddRun(r *Run) error {
	r.Status = RunQueued
	_, err := tx.Exec(`INSERT INTO runs(id,resident_id,kind,name,status,brief,scene,automation_id,slot,created_at,from_run) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.ResidentID, r.Kind, r.Name, r.Status, r.Brief, r.Scene, r.AutomationID, r.Slot, r.CreatedAt.UnixMilli(), r.FromRun)
	return err
}

func (tx *Tx) Run(id string) (*Run, error) {
	r, err := scanRun(tx.QueryRow(`SELECT `+runCols+` FROM runs WHERE id=?`, id))
	return r, one(err)
}

func (tx *Tx) Runs(residentID string, limit int) ([]*Run, error) {
	return list(tx, scanRun, `SELECT `+runCols+` FROM runs WHERE resident_id=? ORDER BY seq DESC LIMIT ?`, residentID, limit)
}

func (tx *Tx) RunsWith(status string) ([]*Run, error) {
	return list(tx, scanRun, `SELECT `+runCols+` FROM runs WHERE status=? ORDER BY seq`, status)
}

func (tx *Tx) SetRun(id, from, to, reason string, now time.Time) (bool, error) {
	col := "ended_at"
	if to == RunRunning {
		col = "started_at"
	}
	return tx.changed(`UPDATE runs SET status=?,reason=?,`+col+`=? WHERE id=? AND status=?`, to, reason, now.UnixMilli(), id, from)
}

// ContinueRun hands an ended run over to its continuation, once.
func (tx *Tx) ContinueRun(id, next string) (bool, error) {
	return tx.changed(`UPDATE runs SET continued_by=?, status=CASE status WHEN 'waiting' THEN 'done' ELSE status END
		WHERE id=? AND continued_by='' AND status NOT IN ('queued','running')`, next, id)
}

func (tx *Tx) SetSession(id, session string) error {
	_, err := tx.Exec(`UPDATE runs SET session=? WHERE id=?`, session, id)
	return err
}

// SetCost records what a run used; cost is in millionths of a dollar.
func (tx *Tx) SetCost(id string, cost int64, kind string, in, out, cached int64) error {
	_, err := tx.Exec(`UPDATE runs SET cost=?,cost_kind=?,tokens_in=?,tokens_out=?,tokens_cached=? WHERE id=?`, cost, kind, in, out, cached, id)
	return err
}

type Spent struct {
	Cost, In, Out, Cached int64
	Estimated             bool // some of it is a guess
	Unpriced              int  // runs whose tokens are known but not what they cost
}

// SpentSince adds up the runs that ended from t on.
func (tx *Tx) SpentSince(residentID string, t time.Time) (s Spent, err error) {
	err = tx.QueryRow(`SELECT coalesce(sum(cost),0),coalesce(sum(tokens_in),0),coalesce(sum(tokens_out),0),coalesce(max(cost_kind='estimated'),0),
		coalesce(sum(tokens_cached),0),coalesce(sum(cost_kind='' AND tokens_in+tokens_out>0),0)
		FROM runs WHERE resident_id=? AND ended_at>=?`, residentID, t.UnixMilli()).Scan(&s.Cost, &s.In, &s.Out, &s.Estimated, &s.Cached, &s.Unpriced)
	return
}

// HoldRun marks a run whose continuation has to wait for the budget.
func (tx *Tx) HoldRun(id string) error {
	_, err := tx.Exec(`UPDATE runs SET held=1 WHERE id=?`, id)
	return err
}

// ReleaseRuns forgets the marks and returns whose they were.
func (tx *Tx) ReleaseRuns(residentID string) ([]string, error) {
	ids, err := list(tx, scanText, `SELECT id FROM runs WHERE resident_id=? AND held=1 ORDER BY seq`, residentID)
	if err == nil && len(ids) > 0 {
		_, err = tx.Exec(`UPDATE runs SET held=0 WHERE resident_id=?`, residentID)
	}
	return ids, err
}

func scanText(s scanner) (v string, err error) { err = s.Scan(&v); return }

// ---- approvals ----

// Approval is a permission request of a CLI, next to the message that shows it.
type Approval struct {
	MessageID, ResidentID, RunID string
	Request                      string // same text, same request
	Answer                       string // "" or the key of the button, see Yes
	Orphan                       bool   // the CLI that asked is gone, the question is not
}

const approvalCols = `message_id,resident_id,run_id,request,answer,orphan`

func scanApproval(s scanner) (*Approval, error) {
	var a Approval
	err := s.Scan(&a.MessageID, &a.ResidentID, &a.RunID, &a.Request, &a.Answer, &a.Orphan)
	return &a, err
}

func (tx *Tx) AddApproval(a *Approval) error {
	_, err := tx.Exec(`INSERT INTO approvals(`+approvalCols+`,rules) VALUES(?,?,?,?,?,?,'[]')`, a.MessageID, a.ResidentID, a.RunID, a.Request, a.Answer, a.Orphan)
	return err
}

func (tx *Tx) Approval(messageID string) (*Approval, error) {
	a, err := scanApproval(tx.QueryRow(`SELECT `+approvalCols+` FROM approvals WHERE message_id=?`, messageID))
	return a, one(err)
}

func (tx *Tx) AnswerApproval(messageID, answer string) error {
	_, err := tx.Exec(`UPDATE approvals SET answer=? WHERE message_id=? AND answer=''`, answer, messageID)
	return err
}

// Orphans marks the unanswered requests of a run that was cut off, and returns
// their messages.
func (tx *Tx) Orphans(runID string) ([]string, error) {
	if _, err := tx.Exec(`UPDATE approvals SET orphan=1 WHERE run_id=? AND answer=''
		AND message_id IN (SELECT id FROM messages WHERE run_id=? AND resolved_at=0)`, runID, runID); err != nil {
		return nil, err
	}
	return list(tx, scanText, `SELECT message_id FROM approvals WHERE run_id=? AND orphan=1`, runID)
}

// OrphanRuns are the runs that wait for an answer although their CLI is gone.
func (tx *Tx) OrphanRuns() ([]string, error) {
	return list(tx, scanText, `SELECT DISTINCT a.run_id FROM approvals a JOIN runs u ON u.id=a.run_id WHERE a.orphan=1 AND u.continued_by=''`)
}

// Yes says whether an answer lets the CLI go on.
func (a *Approval) Yes() bool {
	return strings.HasPrefix(a.Answer, "allow") || strings.HasPrefix(a.Answer, "always")
}

// UseGrant takes up a yes that came after the CLI that asked was gone, once. It
// returns which yes it was, "" if there is none.
func (tx *Tx) UseGrant(fromRun, request string) (answer string, err error) {
	err = tx.QueryRow(`UPDATE approvals SET used=1 WHERE message_id=(SELECT message_id FROM approvals
		WHERE run_id=? AND orphan=1 AND used=0 AND (answer GLOB 'allow*' OR answer GLOB 'always*') AND request=? LIMIT 1)
		RETURNING answer`, fromRun, request).Scan(&answer)
	if one(err) == ErrNotFound {
		return "", nil
	}
	return answer, err
}

// ---- messages ----

type MessageAction struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Style string `json:"style"`
	Input bool   `json:"input"`
	Open  bool   `json:"open"` // only opens the delivery
}

type Message struct {
	ID               string          `json:"id"`
	ResidentID       string          `json:"resident_id"`
	ResidentName     string          `json:"resident_name"`
	RunID            string          `json:"run_id"`
	Kind             string          `json:"kind"`
	Title            string          `json:"title"`
	Body             string          `json:"body"`
	Actions          []MessageAction `json:"actions"`
	Section          string          `json:"section"`
	NeedsYou         bool            `json:"needs_you"`
	CreatedAt        time.Time       `json:"created_at"`
	ReadAt           *time.Time      `json:"read_at"`
	ResolvedAt       *time.Time      `json:"resolved_at"`
	Resolution       string          `json:"resolution"`
	ContextMessageID string          `json:"context_message_id"`
	Delivery         *Delivery       `json:"delivery"`
	Operation        any             `json:"operation"` // filled in by the host

	DeliveryID  string `json:"-"`
	OperationID string `json:"-"`
	SourceKey   string `json:"-"` // makes outbox ingestion repeatable
}

const messageCols = `m.id,m.resident_id,r.name,m.run_id,m.kind,m.title,m.body,m.actions,m.needs_you,m.created_at,m.read_at,m.resolved_at,m.resolution,m.context_message_id,m.delivery_id,m.operation_id`
const messageFrom = ` FROM messages m JOIN residents r ON r.id=m.resident_id `

func scanMessage(s scanner) (*Message, error) {
	var m Message
	var ac string
	var c, rd, rs int64
	if err := s.Scan(&m.ID, &m.ResidentID, &m.ResidentName, &m.RunID, &m.Kind, &m.Title, &m.Body, &ac, &m.NeedsYou, &c, &rd, &rs, &m.Resolution, &m.ContextMessageID, &m.DeliveryID, &m.OperationID); err != nil {
		return nil, err
	}
	m.CreatedAt, m.ReadAt, m.ResolvedAt = time.UnixMilli(c), at(rd), at(rs)
	switch {
	case m.ResolvedAt == nil && (m.NeedsYou || m.Kind == "propose"):
		m.Section = "waiting"
	case m.ReadAt == nil:
		m.Section = "new"
	default:
		m.Section = "earlier"
	}
	return &m, json.Unmarshal([]byte(ac), &m.Actions)
}

// AddMessage inserts a message and reports false when its SourceKey was seen before.
func (tx *Tx) AddMessage(m *Message) (bool, error) {
	if m.ID == "" {
		m.ID = NewID("m")
	}
	if m.Actions == nil {
		m.Actions = []MessageAction{}
	}
	var src any
	if m.SourceKey != "" {
		src = m.SourceKey
	}
	return tx.changed(`INSERT INTO messages(id,resident_id,run_id,kind,title,body,actions,needs_you,created_at,read_at,context_message_id,delivery_id,operation_id,source_key)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`,
		m.ID, m.ResidentID, m.RunID, m.Kind, m.Title, m.Body, js(m.Actions), m.NeedsYou, m.CreatedAt.UnixMilli(), ms(m.ReadAt), m.ContextMessageID, m.DeliveryID, m.OperationID, src)
}

func (tx *Tx) HasSource(residentID, key string) (bool, error) {
	var n int
	err := tx.QueryRow(`SELECT count(*) FROM messages WHERE resident_id=? AND source_key=?`, residentID, key).Scan(&n)
	return n > 0, err
}

func (tx *Tx) Message(id string) (*Message, error) {
	m, err := scanMessage(tx.QueryRow(`SELECT `+messageCols+messageFrom+`WHERE m.id=?`, id))
	if err != nil {
		return nil, one(err)
	}
	return m, tx.attach(m)
}

func (tx *Tx) attach(ms ...*Message) error {
	for _, m := range ms {
		if m.DeliveryID != "" {
			d, err := tx.Delivery(m.DeliveryID)
			if err != nil {
				return err
			}
			m.Delivery = d
		}
	}
	return nil
}

// MessageFilter selects messages. Status is waiting, unread or all.
type MessageFilter struct {
	ResidentID, Status, Before string
	Limit                      int
	User                       bool // include what the user said
}

func (tx *Tx) Messages(f MessageFilter) ([]*Message, error) {
	q, args := `SELECT `+messageCols+messageFrom+`WHERE 1=1`, []any{}
	if f.ResidentID != "" {
		q, args = q+` AND m.resident_id=?`, append(args, f.ResidentID)
	}
	if !f.User {
		q += ` AND m.kind!='user'`
	}
	switch f.Status {
	case "waiting":
		q += ` AND m.needs_you=1 AND m.resolved_at=0`
	case "unread":
		q += ` AND m.read_at=0`
	}
	if f.Before != "" {
		q, args = q+` AND m.seq<(SELECT seq FROM messages WHERE id=?)`, append(args, f.Before)
	}
	out, err := list(tx, scanMessage, q+` ORDER BY m.seq DESC LIMIT ?`, append(args, f.Limit)...)
	if err != nil {
		return nil, err
	}
	return out, tx.attach(out...)
}

func (tx *Tx) RunMessages(runID string) ([]*Message, error) {
	return list(tx, scanMessage, `SELECT `+messageCols+messageFrom+`WHERE m.run_id=? AND m.kind!='user' ORDER BY m.seq`, runID)
}

func (tx *Tx) ReadMessage(id string, now time.Time) error {
	_, err := tx.Exec(`UPDATE messages SET read_at=? WHERE id=? AND read_at=0`, now.UnixMilli(), id)
	return err
}

// Resolve records a decision on a message, once.
func (tx *Tx) Resolve(id, resolution string, now time.Time) (bool, error) {
	return tx.changed(`UPDATE messages SET resolved_at=?,resolution=?,needs_you=0,actions='[]',read_at=CASE read_at WHEN 0 THEN ? ELSE read_at END WHERE id=? AND resolved_at=0`,
		now.UnixMilli(), resolution, now.UnixMilli(), id)
}

// SyncOperationMessage mirrors an operation's state onto its message. When the
// operation starts needing the user again, the message becomes unread again.
func (tx *Tx) SyncOperationMessage(id string, needs bool, actions []MessageAction, resolved *time.Time, resolution string) error {
	if actions == nil {
		actions = []MessageAction{}
	}
	_, err := tx.Exec(`UPDATE messages SET read_at=CASE WHEN ? AND needs_you=0 THEN 0 ELSE read_at END,
		needs_you=?,actions=?,resolved_at=?,resolution=? WHERE id=?`, needs, needs, js(actions), ms(resolved), resolution, id)
	return err
}

// SetBody rewords a message.
func (tx *Tx) SetBody(id, body string) error {
	_, err := tx.Exec(`UPDATE messages SET body=? WHERE id=?`, body, id)
	return err
}

// OpenOf lists the unresolved messages of one kind, except the one with this
// source key.
func (tx *Tx) OpenOf(residentID, kind, but string) ([]string, error) {
	return list(tx, scanText, `SELECT id FROM messages WHERE resident_id=? AND kind=? AND resolved_at=0 AND coalesce(source_key,'')!=?`, residentID, kind, but)
}

type Counts struct{ Unread, Pending, Waiting int }

// Count tallies one resident's messages, or everyone's when id is empty. A
// permission request is pending from the start: the resident stands and waits.
func (tx *Tx) Count(residentID string) (c Counts, err error) {
	err = tx.QueryRow(`SELECT coalesce(sum(read_at=0 AND NOT (asks AND ?!='')),0), coalesce(sum((read_at!=0 OR asks) AND open),0), coalesce(sum(open),0)
		FROM (SELECT read_at, needs_you=1 AND resolved_at=0 AS open, kind='permission' AND resolved_at=0 AS asks FROM messages WHERE ?='' OR resident_id=?)`,
		residentID, residentID, residentID).Scan(&c.Unread, &c.Pending, &c.Waiting)
	return
}

// ---- deliveries ----

type Delivery struct {
	ID         string    `json:"id"`
	ResidentID string    `json:"resident_id"`
	RunID      string    `json:"run_id"`
	MessageID  string    `json:"message_id"`
	Title      string    `json:"title"`
	Summary    string    `json:"summary"`
	FileName   string    `json:"file_name"`
	Mime       string    `json:"mime"`
	Size       int64     `json:"size"`
	Trial      bool      `json:"trial"`
	SavedTo    string    `json:"saved_to"`
	CreatedAt  time.Time `json:"created_at"`
}

const deliveryCols = `id,resident_id,run_id,message_id,title,summary,file_name,mime,size,trial,saved_to,created_at`

func scanDelivery(s scanner) (*Delivery, error) {
	var d Delivery
	var c int64
	err := s.Scan(&d.ID, &d.ResidentID, &d.RunID, &d.MessageID, &d.Title, &d.Summary, &d.FileName, &d.Mime, &d.Size, &d.Trial, &d.SavedTo, &c)
	d.CreatedAt = time.UnixMilli(c)
	return &d, err
}

func (tx *Tx) AddDelivery(d *Delivery) error {
	_, err := tx.Exec(`INSERT INTO deliveries(`+deliveryCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		d.ID, d.ResidentID, d.RunID, d.MessageID, d.Title, d.Summary, d.FileName, d.Mime, d.Size, d.Trial, d.SavedTo, d.CreatedAt.UnixMilli())
	return err
}

func (tx *Tx) Delivery(id string) (*Delivery, error) {
	d, err := scanDelivery(tx.QueryRow(`SELECT `+deliveryCols+` FROM deliveries WHERE id=?`, id))
	return d, one(err)
}

// DeliveredTo says whether this resident put this file there itself.
func (tx *Tx) DeliveredTo(residentID, path string) (ok bool, err error) {
	err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM deliveries WHERE resident_id=? AND saved_to=?)`, residentID, path).Scan(&ok)
	return
}

func (tx *Tx) Deliveries(residentID string, limit int) ([]*Delivery, error) {
	return list(tx, scanDelivery, `SELECT `+deliveryCols+` FROM deliveries WHERE resident_id=? ORDER BY seq DESC LIMIT ?`, residentID, limit)
}

// ---- operations ----

type LogEntry struct {
	At     time.Time `json:"at"`
	State  string    `json:"state"`
	Detail string    `json:"detail"`
}

type FollowupState struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Reason string `json:"reason"`
	Sent   bool   `json:"sent"` // a request went out and its outcome is unknown
}

type Result struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

type Operation struct {
	ID, ResidentID, RunID, MessageID, Name, Title, Target, State string
	Frozen, Hash                                                 string
	Outcome                                                      string // unknown, accepted, rejected
	Attempts, Round                                              int
	Reason                                                       string
	Result                                                       *Result
	Followups                                                    []FollowupState
	Log                                                          []LogEntry
	HandledAt, ConfirmedAt, FinishedAt                           *time.Time
	CreatedAt                                                    time.Time
}

const operationCols = `id,resident_id,run_id,message_id,name,title,target,state,frozen,hash,outcome,attempts,round,reason,result,followups,log,handled_at,created_at,confirmed_at,finished_at`

func scanOperation(s scanner) (*Operation, error) {
	var o Operation
	var res, fu, lg string
	var h, c, cf, f int64
	if err := s.Scan(&o.ID, &o.ResidentID, &o.RunID, &o.MessageID, &o.Name, &o.Title, &o.Target, &o.State, &o.Frozen, &o.Hash, &o.Outcome, &o.Attempts, &o.Round, &o.Reason, &res, &fu, &lg, &h, &c, &cf, &f); err != nil {
		return nil, err
	}
	o.HandledAt, o.CreatedAt, o.ConfirmedAt, o.FinishedAt = at(h), time.UnixMilli(c), at(cf), at(f)
	if res != "" {
		if err := json.Unmarshal([]byte(res), &o.Result); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal([]byte(fu), &o.Followups); err != nil {
		return nil, err
	}
	return &o, json.Unmarshal([]byte(lg), &o.Log)
}

func (tx *Tx) AddOperation(o *Operation) error {
	_, err := tx.Exec(`INSERT INTO operations(id,resident_id,run_id,message_id,name,title,target,state,frozen,hash,followups,log,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		o.ID, o.ResidentID, o.RunID, o.MessageID, o.Name, o.Title, o.Target, o.State, o.Frozen, o.Hash, js(o.Followups), js(o.Log), o.CreatedAt.UnixMilli())
	return err
}

// SaveOperation writes everything that may change. The frozen content and its
// hash are deliberately not among them.
func (tx *Tx) SaveOperation(o *Operation) error {
	res := ""
	if o.Result != nil {
		res = js(o.Result)
	}
	_, err := tx.Exec(`UPDATE operations SET state=?,outcome=?,attempts=?,round=?,reason=?,result=?,followups=?,log=?,handled_at=?,confirmed_at=?,finished_at=? WHERE id=?`,
		o.State, o.Outcome, o.Attempts, o.Round, o.Reason, res, js(o.Followups), js(o.Log), ms(o.HandledAt), ms(o.ConfirmedAt), ms(o.FinishedAt), o.ID)
	return err
}

func (tx *Tx) Operation(id string) (*Operation, error) {
	o, err := scanOperation(tx.QueryRow(`SELECT `+operationCols+` FROM operations WHERE id=?`, id))
	return o, one(err)
}

func (tx *Tx) RunOperations(runID string) ([]*Operation, error) {
	return list(tx, scanOperation, `SELECT `+operationCols+` FROM operations WHERE run_id=? ORDER BY seq`, runID)
}

// LastOperations maps an action's name to its newest operation.
func (tx *Tx) LastOperations(residentID string) (map[string]*Operation, error) {
	all, err := list(tx, scanOperation, `SELECT `+operationCols+` FROM operations WHERE seq IN (SELECT max(seq) FROM operations WHERE resident_id=? GROUP BY name)`, residentID)
	out := map[string]*Operation{}
	for _, o := range all {
		out[o.Name] = o
	}
	return out, err
}

// OperationsIn lists one resident's operations (or everyone's, for "") in the given states.
func (tx *Tx) OperationsIn(residentID string, states ...string) ([]*Operation, error) {
	all, err := list(tx, scanOperation, `SELECT `+operationCols+` FROM operations WHERE (?='' OR resident_id=?) AND state NOT IN ('proposed','declined') ORDER BY seq`, residentID, residentID)
	out := all[:0]
	for _, o := range all {
		for _, s := range states {
			if o.State == s {
				out = append(out, o)
			}
		}
	}
	return out, err
}

// ---- allowances ----

// Allowance is what was last heard about the subscription of a login, "" if
// nothing. A login goes by the name of its executor.
func (tx *Tx) Allowance(login string) (data string, err error) {
	if err = tx.QueryRow(`SELECT data FROM allowances WHERE login=?`, login).Scan(&data); errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return
}

// SetAllowance replaces it; "" forgets it.
func (tx *Tx) SetAllowance(login, data string) error {
	if data == "" {
		_, err := tx.Exec(`DELETE FROM allowances WHERE login=?`, login)
		return err
	}
	_, err := tx.Exec(`INSERT INTO allowances(login,data) VALUES(?,?) ON CONFLICT(login) DO UPDATE SET data=excluded.data`, login, data)
	return err
}
