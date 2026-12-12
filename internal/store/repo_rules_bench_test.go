// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"strconv"
	"testing"
	"time"
)

// benchRules holds 50 000 actions over 5 rules, one run per 100 actions.
func benchRules(b *testing.B) Rules {
	b.Helper()
	ctx := context.Background()
	st, err := Open(ctx, b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = st.Close() })
	classes := []string{"acted", "would-act", "would-act", "would-act", "deferred"}
	err = st.Write(ctx, func(tx *sql.Tx) error {
		var run int64
		for i := range 50000 {
			rule := "rule" + strconv.Itoa(i%5)
			at := time.Now().Add(-time.Duration(50000-i) * time.Minute).UnixMilli()
			if i%100 == 0 {
				if err := tx.QueryRowContext(ctx, "INSERT INTO rule_runs (rule_id, mode, started_at, finished_at) VALUES (?, 'live', ?, ?) RETURNING id",
					rule, at, at).Scan(&run); err != nil {
					return err
				}
			}
			c := classes[i%len(classes)]
			if _, err := tx.ExecContext(ctx, `INSERT INTO rule_actions (run_id, rule_id, mode, candidate, classification, status, created_at)
				VALUES (?, ?, 'live', 'k', ?, ?, ?)`, run, rule, c, c, at); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	return st.Rules()
}

func BenchmarkRuleReads(b *testing.B) {
	r := benchRules(b)
	ctx := context.Background()
	reads := map[string]func() error{
		"actions page": func() error { _, _, err := r.ActionsWhere(ctx, ActionFilter{}, 0, 200); return err },
		"acted page": func() error {
			_, _, err := r.ActionsWhere(ctx, ActionFilter{Classification: "acted"}, 0, 200)
			return err
		},
		"deferred of one rule": func() error {
			_, _, err := r.ActionsWhere(ctx, ActionFilter{Rule: "rule4", Status: "deferred"}, 0, 200)
			return err
		},
		"last runs":              func() error { _, err := r.LastRuns(ctx); return err },
		"acted in the last 24 h": func() error { _, err := r.ActedSince(ctx, time.Now().Add(-24*time.Hour)); return err },
	}
	for name, read := range reads {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if err := read(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
