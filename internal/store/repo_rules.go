// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// RuleAction is one persisted rule action.
type RuleAction struct {
	ID             int64          `json:"id"`
	RunID          int64          `json:"runId"`
	RuleID         string         `json:"ruleId"`
	Mode           string         `json:"mode"`
	Candidate      string         `json:"candidate"`
	Classification string         `json:"classification"`
	Evidence       map[string]any `json:"evidence,omitempty"`
	Ops            []string       `json:"ops"`
	Undo           string         `json:"-"` // opaque undo payload of the rule
	UndoAvailable  bool           `json:"undoAvailable"`
	Status         string         `json:"status"` // planned | acted | failed | undone | purged | would-act | deferred | aborted
	Error          string         `json:"error,omitempty"`
	Cause          error          `json:"-"` // the act's own error, kept for errors.Is; not stored
	CreatedAt      time.Time      `json:"createdAt"`
	ActedAt        *time.Time     `json:"actedAt,omitempty"`
	UndoneAt       *time.Time     `json:"undoneAt,omitempty"`
}

// Rules stores RuleRun and RuleAction (owner: the kernel rule runner).
type Rules struct{ s *Store }

// Rules returns the rule repository.
func (s *Store) Rules() Rules { return Rules{s} }

// StartRun opens a run and returns its id.
func (r Rules) StartRun(ctx context.Context, ruleID, mode string, at time.Time) (int64, error) {
	var id int64
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, "INSERT INTO rule_runs (rule_id, mode, started_at) VALUES (?, ?, ?) RETURNING id",
			ruleID, mode, ms(at)).Scan(&id)
	})
	return id, err
}

// FinishRun closes a run with its counts per classification.
func (r Rules) FinishRun(ctx context.Context, id int64, counts map[string]int, at time.Time) error {
	return r.s.exec(ctx, "UPDATE rule_runs SET finished_at = ?, counts = ? WHERE id = ?", ms(at), jsonText(counts), id)
}

// AddAction persists an action before anything is mutated and returns its id.
func (r Rules) AddAction(ctx context.Context, a RuleAction) (int64, error) {
	var id int64
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `INSERT INTO rule_actions (run_id, rule_id, mode, candidate, classification, evidence,
			ops, undo, status, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, a.RunID, a.RuleID, a.Mode,
			a.Candidate, a.Classification, jsonText(a.Evidence), jsonText(a.Ops), a.Undo, a.Status, ms(a.CreatedAt)).Scan(&id)
	})
	return id, err
}

// FinishAction records the outcome of acting (or undoing).
func (r Rules) FinishAction(ctx context.Context, a RuleAction) error {
	return r.s.exec(ctx, `UPDATE rule_actions SET classification = ?, undo = ?, status = ?, error = ?, acted_at = ?,
		undone_at = ? WHERE id = ?`, a.Classification, a.Undo, a.Status, a.Error, nullMS(a.ActedAt), nullMS(a.UndoneAt), a.ID)
}

const actionCols = `id, run_id, rule_id, mode, candidate, classification, evidence, ops, undo, status, error, created_at,
	acted_at, undone_at`

func scanAction(sc scanner) (RuleAction, error) {
	var a RuleAction
	var ev, ops string
	var created int64
	var acted, undone sql.NullInt64
	err := sc.Scan(&a.ID, &a.RunID, &a.RuleID, &a.Mode, &a.Candidate, &a.Classification, &ev, &ops, &a.Undo, &a.Status,
		&a.Error, &created, &acted, &undone)
	_ = json.Unmarshal([]byte(ev), &a.Evidence) // written by this repository
	_ = json.Unmarshal([]byte(ops), &a.Ops)
	a.CreatedAt, a.ActedAt, a.UndoneAt = fromMS(created), ptrMS(acted), ptrMS(undone)
	a.UndoAvailable = a.Undo != "" && a.Status == "acted"
	return a, err
}

// Action returns one action.
func (r Rules) Action(ctx context.Context, id int64) (RuleAction, bool, error) {
	a, err := scanAction(r.s.R().QueryRowContext(ctx, "SELECT "+actionCols+" FROM rule_actions WHERE id = ?", id))
	ok, err := found(err)
	return a, ok, err
}

// ActionFilter narrows a list of actions; zero fields match everything.
type ActionFilter struct {
	Rule           string
	Classification string
	Status         string
	Run            int64
	Since          time.Time // created at or after
}

// where is the filter as SQL conditions and their arguments.
func (f ActionFilter) where() (string, []any) {
	q, args := "", []any{}
	add := func(on bool, cond string, arg any) {
		if on {
			q += " AND " + cond
			args = append(args, arg)
		}
	}
	add(f.Rule != "", "rule_id = ?", f.Rule)
	add(f.Classification != "", "classification = ?", f.Classification)
	add(f.Status != "", "status = ?", f.Status)
	add(f.Run > 0, "run_id = ?", f.Run)
	add(!f.Since.IsZero(), "created_at >= ?", ms(f.Since))
	return q, args
}

// Actions pages actions newest first.
func (r Rules) Actions(ctx context.Context, cursor int64, limit int) ([]RuleAction, int64, error) {
	return r.ActionsWhere(ctx, ActionFilter{}, cursor, limit)
}

// ActionsWhere pages the actions matching f newest first; next is the
// cursor of the following page, 0 on the last one.
func (r Rules) ActionsWhere(ctx context.Context, f ActionFilter, cursor int64, limit int) ([]RuleAction, int64, error) {
	cond, args := f.where()
	return r.actionPage(ctx, "id < ?"+cond, append([]any{startCursor(cursor)}, args...), limit)
}

// actionPage lists the actions matching where newest first, at most limit;
// next is the last id when the page is full.
func (r Rules) actionPage(ctx context.Context, where string, args []any, limit int) ([]RuleAction, int64, error) {
	out := []RuleAction{}
	err := eachRow(ctx, r.s.R(), scanAction, func(a RuleAction) error { out = append(out, a); return nil },
		"SELECT "+actionCols+" FROM rule_actions WHERE "+where+" ORDER BY id DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, 0, err
	}
	return out, nextCursor(len(out), limit, func() int64 { return out[len(out)-1].ID }), nil
}

func startCursor(cursor int64) int64 {
	if cursor <= 0 {
		return 1<<63 - 1
	}
	return cursor
}

func nextCursor(n, limit int, last func() int64) int64 {
	if n == limit && limit > 0 {
		return last()
	}
	return 0
}

// RuleRun is one stored run of a rule.
type RuleRun struct {
	ID         int64          `json:"id"`
	RuleID     string         `json:"ruleId"`
	Mode       string         `json:"mode"`
	StartedAt  time.Time      `json:"startedAt"`
	FinishedAt *time.Time     `json:"finishedAt,omitempty"`
	Counts     map[string]int `json:"counts"`
}

const ruleRunCols = "id, rule_id, mode, started_at, finished_at, counts"

func scanRuleRun(sc scanner) (RuleRun, error) {
	var run RuleRun
	var started int64
	var finished sql.NullInt64
	var counts string
	err := sc.Scan(&run.ID, &run.RuleID, &run.Mode, &started, &finished, &counts)
	run.Counts = map[string]int{}
	_ = json.Unmarshal([]byte(counts), &run.Counts) // written by this repository
	run.StartedAt, run.FinishedAt = fromMS(started), ptrMS(finished)
	return run, err
}

// Runs pages a rule's runs newest first.
func (r Rules) Runs(ctx context.Context, ruleID string, cursor int64, limit int) ([]RuleRun, int64, error) {
	out := []RuleRun{}
	err := eachRow(ctx, r.s.R(), scanRuleRun, func(run RuleRun) error { out = append(out, run); return nil },
		"SELECT "+ruleRunCols+" FROM rule_runs WHERE rule_id = ? AND id < ? ORDER BY id DESC LIMIT ?", ruleID, startCursor(cursor), limit)
	if err != nil {
		return nil, 0, err
	}
	return out, nextCursor(len(out), limit, func() int64 { return out[len(out)-1].ID }), nil
}

// Run returns one run.
func (r Rules) Run(ctx context.Context, id int64) (RuleRun, bool, error) {
	run, err := scanRuleRun(r.s.R().QueryRowContext(ctx, "SELECT "+ruleRunCols+" FROM rule_runs WHERE id = ?", id))
	ok, err := found(err)
	return run, ok, err
}

// LastRuns returns the newest run of every rule that ran, by rule id.
func (r Rules) LastRuns(ctx context.Context) (map[string]RuleRun, error) {
	out := map[string]RuleRun{}
	err := eachRow(ctx, r.s.R(), scanRuleRun, func(run RuleRun) error { out[run.RuleID] = run; return nil },
		"SELECT "+ruleRunCols+" FROM rule_runs WHERE id IN (SELECT max(id) FROM rule_runs GROUP BY rule_id)")
	return out, err
}

// ActedSince counts, per rule, the actions classified acted created at or
// after t (undone ones included: they acted).
// Grouping by +rule_id keeps the read on the created_at index: the window
// holds few of the stored actions.
func (r Rules) ActedSince(ctx context.Context, t time.Time) (map[string]int, error) {
	type row struct {
		rule string
		n    int
	}
	out := map[string]int{}
	scan := func(sc scanner) (row, error) { var v row; return v, sc.Scan(&v.rule, &v.n) }
	err := eachRow(ctx, r.s.R(), scan, func(v row) error { out[v.rule] = v.n; return nil },
		"SELECT rule_id, count(*) FROM rule_actions WHERE classification = 'acted' AND created_at >= ? GROUP BY +rule_id", ms(t))
	return out, err
}

// ActedBefore streams acted actions of a rule created before t (e.g. recycle
// entries old enough to purge).
func (r Rules) ActedBefore(ctx context.Context, ruleID string, t time.Time, fn func(RuleAction) error) error {
	rows, err := r.s.R().QueryContext(ctx, "SELECT "+actionCols+` FROM rule_actions WHERE rule_id = ? AND status = 'acted'
		AND created_at < ? ORDER BY id`, ruleID, ms(t))
	if err != nil {
		return err
	}
	var list []RuleAction
	for rows.Next() {
		a, err := scanAction(rows)
		if err != nil {
			rows.Close()
			return err
		}
		list = append(list, a)
	}
	rows.Close()
	for _, a := range list {
		if err := fn(a); err != nil {
			return err
		}
	}
	return rows.Err()
}
