// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// ReleasingBetween streams, in id order, the movies with an in-cinemas,
// digital or physical release date in [from, to).
func (r Movies) ReleasingBetween(ctx context.Context, from, to time.Time, fn func(domain.Movie) error) error {
	f, t := ms(from), ms(to)
	return r.query(ctx, fn, "SELECT "+movieCols+` FROM movies WHERE (in_cinemas >= ? AND in_cinemas < ?)
		OR (digital >= ? AND digital < ?) OR (physical >= ? AND physical < ?) ORDER BY id`, f, t, f, t, f, t)
}

// LiveItems lists the items of a kind that a live download (not imported,
// removed or failed) links, every item of a pack included.
func (r Queue) LiveItems(ctx context.Context, kind domain.MediaKind) (map[int64]bool, error) {
	ids, err := queryAll(ctx, r.s.R(), func(sc scanner) (id int64, err error) { return id, sc.Scan(&id) },
		`SELECT DISTINCT l.item_id FROM downloads d JOIN download_links l ON l.download_id = d.id
		WHERE l.item_kind = ? AND d.state NOT IN ('imported', 'removed', 'failed')`, string(kind))
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}
