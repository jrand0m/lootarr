// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
)

// SearchResults keeps indexer answers for a while (writer: the caching
// indexers). Download links are sealed.
type SearchResults struct{ s *Store }

// SearchResults returns the stored-answer repository.
func (s *Store) SearchResults() SearchResults { return SearchResults{s} }

var _ nice.Store = SearchResults{}

// Put stores an answer, replacing the one for the same request, then drops
// answers stored before expire and keeps only the newest max.
func (r SearchResults) Put(ctx context.Context, e nice.Entry, expire time.Time, max int) error {
	links, err := r.seal(e.Releases)
	if err != nil {
		return err
	}
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO search_results (indexer, key, scope, season, narrowed, complete, stored_at, swarm_at, releases, links_sealed)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (indexer, key) DO UPDATE SET scope = excluded.scope, season = excluded.season,
			narrowed = excluded.narrowed, complete = excluded.complete, stored_at = excluded.stored_at, swarm_at = excluded.swarm_at,
			releases = excluded.releases, links_sealed = excluded.links_sealed`,
			e.Indexer, e.Key, e.Scope, e.Season, e.Narrowed, e.Complete, ms(e.StoredAt), ms(e.SwarmAt), jsonText(e.Releases), links); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM search_results WHERE stored_at < ? OR rowid NOT IN
			(SELECT rowid FROM search_results ORDER BY stored_at DESC, rowid DESC LIMIT ?)`, ms(expire), max)
		return err
	})
}

// seal seals each release's download link.
func (r SearchResults) seal(rels []domain.Release) (string, error) {
	links := make([]string, len(rels))
	for i, rel := range rels {
		var err error
		if links[i], err = r.s.Encrypt(rel.DownloadURL); err != nil {
			return "", err
		}
	}
	return jsonText(links), nil
}

const searchResultCols = `indexer, key, scope, season, narrowed, complete, stored_at, swarm_at, releases, links_sealed`

// Exact is the newest answer to exactly this request stored since.
func (r SearchResults) Exact(ctx context.Context, indexer domain.ObjectKey, key string, since time.Time) (nice.Entry, bool, error) {
	return r.one(ctx, `SELECT `+searchResultCols+` FROM search_results WHERE indexer = ? AND key = ? AND stored_at >= ?`, indexer, key, ms(since))
}

// Wider is the newest complete, not narrowed answer of the scope for the season.
func (r SearchResults) Wider(ctx context.Context, indexer domain.ObjectKey, scope string, season int, since time.Time) (nice.Entry, bool, error) {
	return r.one(ctx, `SELECT `+searchResultCols+` FROM search_results WHERE indexer = ? AND scope = ? AND season = ?
		AND complete = 1 AND narrowed = 0 AND stored_at >= ? ORDER BY stored_at DESC LIMIT 1`, indexer, scope, season, ms(since))
}

func (r SearchResults) one(ctx context.Context, q string, args ...any) (nice.Entry, bool, error) {
	var (
		e                nice.Entry
		stored, swarm    int64
		body, sealedJSON string
	)
	err := r.s.R().QueryRowContext(ctx, q, args...).Scan(&e.Indexer, &e.Key, &e.Scope, &e.Season, &e.Narrowed, &e.Complete,
		&stored, &swarm, &body, &sealedJSON)
	if ok, err := found(err); !ok {
		return nice.Entry{}, false, err
	}
	e.StoredAt, e.SwarmAt = time.UnixMilli(stored).UTC(), time.UnixMilli(swarm).UTC()
	var sealed []string
	if err := errors.Join(json.Unmarshal([]byte(body), &e.Releases), json.Unmarshal([]byte(sealedJSON), &sealed)); err != nil {
		return nice.Entry{}, false, err
	}
	for i := range min(len(sealed), len(e.Releases)) {
		url, err := r.s.Decrypt(sealed[i])
		if err != nil {
			return nice.Entry{}, false, err
		}
		e.Releases[i].DownloadURL = url
	}
	return e, true, nil
}

// Swarm replaces an answer's releases (fresh seeder counts); the links stay.
func (r SearchResults) Swarm(ctx context.Context, indexer domain.ObjectKey, key string, rels []domain.Release, at time.Time) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE search_results SET releases = ?, swarm_at = ? WHERE indexer = ? AND key = ?`,
			jsonText(rels), ms(at), indexer, key)
		return err
	})
}
