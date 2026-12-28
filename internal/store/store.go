// Package store is the SQLite layer. All access goes through Store.Do, one
// transaction at a time.
package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Greebbie/livingroom/internal/lang"
)

var ErrNotFound = errors.New("not found")

const schema = `
CREATE TABLE IF NOT EXISTS residents(
  seq INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT UNIQUE NOT NULL, dir TEXT UNIQUE NOT NULL,
  name TEXT NOT NULL, appearance TEXT NOT NULL, look INTEGER NOT NULL,
  agent TEXT NOT NULL, model TEXT NOT NULL, effort TEXT NOT NULL, connection_id TEXT NOT NULL,
  delivery_dir TEXT NOT NULL, source TEXT NOT NULL,
  actions TEXT NOT NULL, tools TEXT NOT NULL, origin TEXT NOT NULL,
  resting INTEGER NOT NULL, rest_until INTEGER NOT NULL, moved_in_at INTEGER NOT NULL,
  permission TEXT NOT NULL, budget INTEGER NOT NULL, notify TEXT NOT NULL, on_disk INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS connections(
  seq INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT UNIQUE NOT NULL, name TEXT NOT NULL, base_url TEXT NOT NULL,
  prices TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS services(
  resident_id TEXT NOT NULL, name TEXT NOT NULL, base_url TEXT NOT NULL, PRIMARY KEY(resident_id, name)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS automations(
  seq INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT UNIQUE NOT NULL, resident_id TEXT NOT NULL,
  key TEXT NOT NULL, name TEXT NOT NULL, prompt TEXT NOT NULL, cron TEXT NOT NULL, timezone TEXT NOT NULL,
  missed TEXT NOT NULL, enabled INTEGER NOT NULL, cursor_at INTEGER NOT NULL,
  on_folder TEXT NOT NULL, on_match TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS slots(
  automation_id TEXT NOT NULL, slot TEXT NOT NULL, state TEXT NOT NULL, due_at INTEGER NOT NULL,
  PRIMARY KEY(automation_id, slot)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS runs(
  seq INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT UNIQUE NOT NULL, resident_id TEXT NOT NULL,
  kind TEXT NOT NULL, name TEXT NOT NULL, status TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '',
  brief TEXT NOT NULL, scene TEXT NOT NULL, automation_id TEXT NOT NULL DEFAULT '', slot TEXT NOT NULL DEFAULT '',
  continued_by TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL, started_at INTEGER NOT NULL DEFAULT 0, ended_at INTEGER NOT NULL DEFAULT 0,
  session TEXT NOT NULL DEFAULT '', from_run TEXT NOT NULL DEFAULT '', held INTEGER NOT NULL DEFAULT 0,
  cost INTEGER NOT NULL DEFAULT 0, cost_kind TEXT NOT NULL DEFAULT '', tokens_in INTEGER NOT NULL DEFAULT 0,
  tokens_out INTEGER NOT NULL DEFAULT 0, tokens_cached INTEGER NOT NULL DEFAULT 0);
CREATE UNIQUE INDEX IF NOT EXISTS runs_slot ON runs(automation_id, slot) WHERE automation_id != '';
CREATE INDEX IF NOT EXISTS runs_resident ON runs(resident_id, seq);
CREATE TABLE IF NOT EXISTS messages(
  seq INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT UNIQUE NOT NULL, resident_id TEXT NOT NULL,
  run_id TEXT NOT NULL, kind TEXT NOT NULL, title TEXT NOT NULL, body TEXT NOT NULL,
  actions TEXT NOT NULL, needs_you INTEGER NOT NULL, created_at INTEGER NOT NULL,
  read_at INTEGER NOT NULL DEFAULT 0, resolved_at INTEGER NOT NULL DEFAULT 0,
  resolution TEXT NOT NULL DEFAULT '', context_message_id TEXT NOT NULL DEFAULT '',
  delivery_id TEXT NOT NULL DEFAULT '', operation_id TEXT NOT NULL DEFAULT '', source_key TEXT);
CREATE UNIQUE INDEX IF NOT EXISTS messages_source ON messages(resident_id, source_key) WHERE source_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS messages_resident ON messages(resident_id, seq);
CREATE INDEX IF NOT EXISTS messages_run ON messages(run_id);
CREATE TABLE IF NOT EXISTS operations(
  seq INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT UNIQUE NOT NULL, resident_id TEXT NOT NULL,
  run_id TEXT NOT NULL, message_id TEXT NOT NULL, name TEXT NOT NULL, title TEXT NOT NULL,
  target TEXT NOT NULL, state TEXT NOT NULL, frozen TEXT NOT NULL, hash TEXT NOT NULL,
  outcome TEXT NOT NULL DEFAULT '', attempts INTEGER NOT NULL DEFAULT 0, round INTEGER NOT NULL DEFAULT 0,
  reason TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '', followups TEXT NOT NULL,
  log TEXT NOT NULL, handled_at INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL,
  confirmed_at INTEGER NOT NULL DEFAULT 0, finished_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS operations_state ON operations(state);
CREATE TABLE IF NOT EXISTS deliveries(
  seq INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT UNIQUE NOT NULL, resident_id TEXT NOT NULL,
  run_id TEXT NOT NULL, message_id TEXT NOT NULL, title TEXT NOT NULL, summary TEXT NOT NULL,
  file_name TEXT NOT NULL, mime TEXT NOT NULL, size INTEGER NOT NULL, trial INTEGER NOT NULL,
  saved_to TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS approvals(
  message_id TEXT PRIMARY KEY, resident_id TEXT NOT NULL, run_id TEXT NOT NULL, request TEXT NOT NULL, rules TEXT NOT NULL,
  answer TEXT NOT NULL DEFAULT '', orphan INTEGER NOT NULL DEFAULT 0, used INTEGER NOT NULL DEFAULT 0) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS approvals_run ON approvals(run_id);
CREATE TABLE IF NOT EXISTS allowances(login TEXT PRIMARY KEY, data TEXT NOT NULL) WITHOUT ROWID;
PRAGMA user_version = 2;
`

// Store owns livingroom.db. It holds an exclusive lock for as long as it is
// open, so two services can never recover and submit the same operation.
type Store struct{ db *sql.DB }

func Open(home string) (*Store, error) {
	// busy_timeout is short: a second process should be told, not left waiting.
	q := url.Values{"_pragma": {"busy_timeout(1500)", "locking_mode(EXCLUSIVE)", "journal_mode(WAL)", "synchronous(FULL)", "cache_size(-1024)"},
		"_txlock": {"immediate"}}
	p := filepath.ToSlash(filepath.Join(home, "livingroom.db"))
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // C:/… must become file:///C:/…
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: q.Encode()}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one connection keeps the lock and serialises writers
	var version int
	err = db.QueryRow(`PRAGMA user_version`).Scan(&version)
	if err == nil && version != 0 && version != 2 {
		db.Close()
		return nil, lang.Errorf("此数据目录由其他版本的 LivingRoom 使用，无法打开：%s", home)
	}
	if err == nil {
		_, err = db.Exec(schema)
	}
	if err != nil {
		db.Close()
		if strings.Contains(err.Error(), "locked") || strings.Contains(err.Error(), "SQLITE_BUSY") {
			return nil, lang.Errorf("另一个 LivingRoom 正在使用此数据目录：%s", home)
		}
		return nil, fmt.Errorf("open database: %w", err)
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Tx is one transaction. Never call Store.Do inside Do: there is one connection.
type Tx struct{ *sql.Tx }

func (s *Store) Do(fn func(*Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(&Tx{tx}); err != nil {
		return err
	}
	return tx.Commit()
}

// NewID returns a random identifier with a readable prefix.
func NewID(prefix string) string {
	b := make([]byte, 10)
	rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func ms(t *time.Time) int64 {
	if t == nil || t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func at(v int64) *time.Time {
	if v == 0 {
		return nil
	}
	t := time.UnixMilli(v)
	return &t
}

func js(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only our own plain structs get here
	}
	return string(b)
}

func one(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

type scanner interface{ Scan(...any) error }

func list[T any](tx *Tx, scan func(scanner) (T, error), q string, args ...any) ([]T, error) {
	rows, err := tx.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// changed runs a statement and reports whether it touched a row. It is the
// compare-and-set used for every decision that may only take effect once.
func (tx *Tx) changed(q string, args ...any) (bool, error) {
	r, err := tx.Exec(q, args...)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}
