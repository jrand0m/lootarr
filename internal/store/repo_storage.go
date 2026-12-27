// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/storage"
)

// Storage persists the storage watch: folders, paused downloads, outage.
type Storage struct{ s *Store }

// Storage returns the storage watch repository.
func (s *Store) Storage() Storage { return Storage{s} }

func (r Storage) exec(ctx context.Context, query string, args ...any) error {
	return r.s.exec(ctx, query, args...)
}

// SaveFolder upserts a watched folder.
func (r Storage) SaveFolder(ctx context.Context, f storage.Folder) error {
	clients := make([]string, len(f.Clients))
	for i, c := range f.Clients {
		clients[i] = string(c)
	}
	return r.exec(ctx, `INSERT OR REPLACE INTO storage_folders (path, clients, phase, reason, mount, since, good_since, returned_at, flaps)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, f.Path, strings.Join(clients, ","), string(f.Phase), f.Reason, f.Mount,
		msOrZero(f.Since), msOrZero(f.GoodSince), msOrZero(f.ReturnedAt), f.Flaps)
}

// DeleteFolder forgets a folder.
func (r Storage) DeleteFolder(ctx context.Context, path string) error {
	return r.exec(ctx, "DELETE FROM storage_folders WHERE path = ?", path)
}

// Folders lists the watched folders.
func (r Storage) Folders(ctx context.Context) ([]storage.Folder, error) {
	rows, err := r.s.R().QueryContext(ctx, `SELECT path, clients, phase, reason, mount, since, good_since, returned_at, flaps
		FROM storage_folders ORDER BY path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storage.Folder
	for rows.Next() {
		var f storage.Folder
		var clients, phase string
		var since, good, returned int64
		if err := rows.Scan(&f.Path, &clients, &phase, &f.Reason, &f.Mount, &since, &good, &returned, &f.Flaps); err != nil {
			return nil, err
		}
		for _, c := range strings.FieldsFunc(clients, func(r rune) bool { return r == ',' }) {
			f.Clients = append(f.Clients, domain.ObjectKey(c))
		}
		f.Phase = storage.Phase(phase)
		f.Since, f.GoodSince, f.ReturnedAt = fromMSOrZero(since), fromMSOrZero(good), fromMSOrZero(returned)
		out = append(out, f)
	}
	return out, rows.Err()
}

// SavePaused upserts a download lootarr paused.
func (r Storage) SavePaused(ctx context.Context, p storage.Paused) error {
	return r.exec(ctx, "INSERT OR REPLACE INTO storage_paused (downloader, client_id, name, paused_at, tries) VALUES (?, ?, ?, ?, ?)",
		string(p.Client), p.ID, p.Name, ms(p.At), p.Tries)
}

// DeletePaused forgets a paused download.
func (r Storage) DeletePaused(ctx context.Context, client domain.ObjectKey, id string) error {
	return r.exec(ctx, "DELETE FROM storage_paused WHERE downloader = ? AND client_id = ?", string(client), id)
}

// Paused lists the downloads lootarr paused.
func (r Storage) Paused(ctx context.Context) ([]storage.Paused, error) {
	rows, err := r.s.R().QueryContext(ctx, "SELECT downloader, client_id, name, paused_at, tries FROM storage_paused ORDER BY downloader, client_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storage.Paused
	for rows.Next() {
		var p storage.Paused
		var client string
		var at int64
		if err := rows.Scan(&client, &p.ID, &p.Name, &at, &p.Tries); err != nil {
			return nil, err
		}
		p.Client, p.At = domain.ObjectKey(client), fromMS(at)
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetOutage remembers the outage the user was told about; zero: it is over.
func (r Storage) SetOutage(ctx context.Context, since time.Time) error {
	if since.IsZero() {
		return r.exec(ctx, "DELETE FROM storage_outage")
	}
	return r.exec(ctx, "INSERT OR REPLACE INTO storage_outage (id, since) VALUES (1, ?)", ms(since))
}

// Outage is when the outage the user was told about began; zero: none.
func (r Storage) Outage(ctx context.Context) (time.Time, error) {
	var since int64
	err := r.s.R().QueryRowContext(ctx, "SELECT since FROM storage_outage").Scan(&since)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	return fromMSOrZero(since), err
}

// SampleFiles names up to n library files on record below a folder.
func (r Library) SampleFiles(ctx context.Context, dir string, n int) ([]string, error) {
	prefix := strings.TrimRight(dir, `/\`)
	rows, err := r.s.R().QueryContext(ctx, `SELECT path FROM library_files
		WHERE path > ?1 AND path < ?1 || char(1114111) AND substr(path, length(?1) + 1, 1) IN ('/', '\') LIMIT ?2`, prefix, n)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(sc scanner) (p string, err error) {
		err = sc.Scan(&p)
		return p, err
	})
}
