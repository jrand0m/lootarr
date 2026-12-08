// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/jrand0m/lootarr/internal/rotation"
)

// Rotation persists the queue rotation record of each active download.
type Rotation struct{ s *Store }

// Rotation returns the rotation repository.
func (s *Store) Rotation() Rotation { return Rotation{s} }

// msOrZero stores the zero time as 0.
func msOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return ms(t)
}

func fromMSOrZero(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return fromMS(v)
}

// Save upserts records in one transaction.
func (r Rotation) Save(ctx context.Context, recs []rotation.Record) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		for _, x := range recs {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO download_rotation (download_id, phase, trials,
				trial_start, trial_bytes, rate, measured, last_bytes, last_seen, first_seen, progress_at, wait_until,
				seeds_at_trial, scrape_seeds, scrape_peers, scraped_at, downplayed_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				x.DownloadID, string(x.Phase), x.Trials, msOrZero(x.TrialStart), x.TrialBytes, x.Rate, x.Measured,
				x.LastBytes, msOrZero(x.LastSeen), msOrZero(x.FirstSeen), msOrZero(x.ProgressAt), msOrZero(x.WaitUntil),
				x.SeedsAtTrial, x.ScrapeSeeds, x.ScrapePeers, msOrZero(x.ScrapedAt), msOrZero(x.DownplayedAt)); err != nil {
				return err
			}
		}
		return nil
	})
}

// All returns every record keyed by download id.
func (r Rotation) All(ctx context.Context) (map[int64]rotation.Record, error) {
	rows, err := r.s.R().QueryContext(ctx, `SELECT download_id, phase, trials, trial_start, trial_bytes, rate, measured,
		last_bytes, last_seen, first_seen, progress_at, wait_until, seeds_at_trial, scrape_seeds, scrape_peers,
		scraped_at, downplayed_at FROM download_rotation`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]rotation.Record{}
	for rows.Next() {
		x, err := scanRotation(rows)
		if err != nil {
			return nil, err
		}
		out[x.DownloadID] = x
	}
	return out, rows.Err()
}

func scanRotation(rows *sql.Rows) (rotation.Record, error) {
	var x rotation.Record
	var phase string
	var start, seen, first, progress, wait, scraped, downplayed int64
	if err := rows.Scan(&x.DownloadID, &phase, &x.Trials, &start, &x.TrialBytes, &x.Rate, &x.Measured,
		&x.LastBytes, &seen, &first, &progress, &wait, &x.SeedsAtTrial, &x.ScrapeSeeds, &x.ScrapePeers,
		&scraped, &downplayed); err != nil {
		return x, err
	}
	x.Phase = rotation.Phase(phase)
	x.TrialStart, x.LastSeen, x.FirstSeen = fromMSOrZero(start), fromMSOrZero(seen), fromMSOrZero(first)
	x.ProgressAt, x.WaitUntil, x.ScrapedAt = fromMSOrZero(progress), fromMSOrZero(wait), fromMSOrZero(scraped)
	x.DownplayedAt = fromMSOrZero(downplayed)
	return x, nil
}

// Delete drops the records of the given downloads.
func (r Rotation) Delete(ctx context.Context, ids []int64) error {
	return r.s.execEach(ctx, `DELETE FROM download_rotation WHERE download_id = ?`, ids)
}
