// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"strings"
)

// RecycleQuery filters and pages the recycle area.
type RecycleQuery struct {
	Reason string // upgrade-replaced | restore | adopt | item-deleted
	Kind   string // media kind of the recycled file's item
	Q      string // part of the original path or the item title, any case
	Cursor int64  // id of the previous page's last action
	Limit  int
}

// recycledWhere selects the files still in the recycle area: acted actions
// of the recycling rules.
const recycledWhere = "rule_id IN ('upgradereplace', 'itemdelete') AND status = 'acted'"

// reasonWhere maps a recycle reason to its condition; an upgrade replace
// with no recorded cause was an upgrade.
var reasonWhere = map[string]string{
	"item-deleted":     "rule_id = 'itemdelete'",
	"upgrade-replaced": "rule_id = 'upgradereplace' AND coalesce(json_extract(evidence, '$.cause'), 'upgrade') = 'upgrade'",
	"restore":          "rule_id = 'upgradereplace' AND json_extract(evidence, '$.cause') = 'restore'",
	"adopt":            "rule_id = 'upgradereplace' AND json_extract(evidence, '$.cause') = 'adopt'",
}

// Recycled pages the files still in the recycle area, newest first.
func (r Rules) Recycled(ctx context.Context, q RecycleQuery) ([]RuleAction, int64, error) {
	where, args := []string{recycledWhere}, []any{}
	if c, ok := reasonWhere[q.Reason]; ok {
		where = append(where, c)
	}
	if q.Kind != "" {
		where, args = append(where, "json_extract(evidence, '$.item') LIKE ? || ':%'"), append(args, q.Kind)
	}
	if q.Q != "" {
		needle := strings.ToLower(q.Q)
		where = append(where, "(instr(lower(candidate), ?) > 0 OR instr(lower(coalesce(json_extract(evidence, '$.title'), '')), ?) > 0)")
		args = append(args, needle, needle)
	}
	if q.Cursor > 0 {
		where, args = append(where, "id < ?"), append(args, q.Cursor)
	}
	rows, err := r.s.R().QueryContext(ctx, "SELECT "+actionCols+" FROM rule_actions WHERE "+strings.Join(where, " AND ")+
		" ORDER BY id DESC LIMIT ?", append(args, q.Limit)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []RuleAction{}
	for rows.Next() {
		a, err := scanAction(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	var next int64
	if q.Limit > 0 && len(out) == q.Limit {
		next = out[len(out)-1].ID
	}
	return out, next, rows.Err()
}

// RecycledTotals counts the files in the recycle area and their recorded size.
func (r Rules) RecycledTotals(ctx context.Context) (int, int64, error) {
	var n int
	var size int64
	err := r.s.R().QueryRowContext(ctx, "SELECT count(*), coalesce(sum(json_extract(evidence, '$.size')), 0) FROM rule_actions WHERE "+
		recycledWhere).Scan(&n, &size)
	return n, size, err
}

// SetStatus changes one action's status.
func (r Rules) SetStatus(ctx context.Context, id int64, status string) error {
	return r.s.exec(ctx, "UPDATE rule_actions SET status = ? WHERE id = ?", status, id)
}
