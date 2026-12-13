// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Library stores library files and import records (writer: importer).
type Library struct{ s *Store }

// Library returns the library repository.
func (s *Store) Library() Library { return Library{s} }

// SaveFile upserts a library file by path and returns it with its id.
func (r Library) SaveFile(ctx context.Context, f domain.LibraryFile) (domain.LibraryFile, error) {
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `INSERT INTO library_files (item_kind, item_id, path, size, quality, format_score,
			release_group, revision, edition, added_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (path) DO UPDATE SET item_kind = excluded.item_kind, item_id = excluded.item_id, size = excluded.size,
			quality = excluded.quality, format_score = excluded.format_score, release_group = excluded.release_group,
			revision = excluded.revision, edition = excluded.edition RETURNING id`,
			string(f.Item.Kind), f.Item.ID, f.Path, f.Size, f.Quality, f.FormatScore, f.Group, f.Revision, f.Edition,
			ms(f.AddedAt)).Scan(&f.ID)
	})
	return f, err
}

const fileCols = "id, item_kind, item_id, path, size, quality, format_score, release_group, revision, edition, added_at, replace_selected"

func scanFile(sc scanner) (domain.LibraryFile, error) {
	var f domain.LibraryFile
	var kind string
	var added int64
	err := sc.Scan(&f.ID, &kind, &f.Item.ID, &f.Path, &f.Size, &f.Quality, &f.FormatScore, &f.Group, &f.Revision, &f.Edition, &added, &f.Replace)
	f.Item.Kind, f.AddedAt = domain.MediaKind(kind), fromMS(added)
	return f, err
}

// File returns a library file by id.
func (r Library) File(ctx context.Context, id int64) (domain.LibraryFile, bool, error) {
	return r.fileWhere(ctx, "id = ?", id)
}

// FileByPath returns the library file recorded at a path.
func (r Library) FileByPath(ctx context.Context, path string) (domain.LibraryFile, bool, error) {
	return r.fileWhere(ctx, "path = ?", path)
}

func (r Library) fileWhere(ctx context.Context, where string, arg any) (domain.LibraryFile, bool, error) {
	f, err := scanFile(r.s.R().QueryRowContext(ctx, "SELECT "+fileCols+" FROM library_files WHERE "+where, arg))
	ok, err := found(err)
	return f, ok, err
}

// FilesOf lists the library files of an item.
func (r Library) FilesOf(ctx context.Context, item domain.ItemRef) ([]domain.LibraryFile, error) {
	return r.files(ctx, "SELECT "+fileCols+" FROM library_files WHERE item_kind = ? AND item_id = ? ORDER BY id",
		string(item.Kind), item.ID)
}

// Files lists every library file by id.
func (r Library) Files(ctx context.Context) ([]domain.LibraryFile, error) {
	return r.files(ctx, "SELECT "+fileCols+" FROM library_files ORDER BY id")
}

func (r Library) files(ctx context.Context, q string, args ...any) ([]domain.LibraryFile, error) {
	rows, err := r.s.R().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.LibraryFile
	for rows.Next() {
		f, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// SetPath records that a library file moved; setting it twice is fine.
func (r Library) SetPath(ctx context.Context, id int64, path string) error {
	return r.s.exec(ctx, "UPDATE library_files SET path = ? WHERE id = ?", path, id)
}

// MarkReplace sets or clears a file's "replace although above its profile" mark.
func (r Library) MarkReplace(ctx context.Context, id int64, on bool) error {
	return r.s.exec(ctx, "UPDATE library_files SET replace_selected = ? WHERE id = ?", on, id)
}

// DeleteFile removes a library file record; deleting twice is fine.
func (r Library) DeleteFile(ctx context.Context, id int64) error {
	return r.s.exec(ctx, "DELETE FROM library_files WHERE id = ?", id)
}

// linkedTables are the items that point at a library file, with the
// reference each row stands for.
var linkedTables = []struct {
	table   string
	kind    domain.MediaKind
	variant string
}{
	{"movies", domain.KindMovie, ""},
	{"episodes", domain.KindTV, ""},
	{"tracks", domain.KindMusic, domain.VariantTrack},
}

// Release drops the record of a file that is gone from disk and clears the
// file link of every movie, episode and track that pointed at it, in one
// transaction. It acts only while the record still has path, so a file
// moved meanwhile is kept; releasing twice is fine. It returns the items
// that lost the file and whether the record was dropped.
func (r Library) Release(ctx context.Context, id int64, path string) ([]domain.ItemRef, bool, error) {
	var items []domain.ItemRef
	released := false
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM library_files WHERE id = ? AND path = ?", id, path)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		released = true
		for _, l := range linkedTables {
			refs, err := unlink(ctx, tx, l.table, id)
			if err != nil {
				return err
			}
			for _, rid := range refs {
				items = append(items, domain.ItemRef{Kind: l.kind, ID: rid, Variant: l.variant})
			}
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return items, released, nil
}

// unlink clears the file link of the rows of table that point at fileID and
// returns their ids, ascending.
func unlink(ctx context.Context, tx *sql.Tx, table string, fileID int64) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, "UPDATE "+table+" SET file_id = 0 WHERE file_id = ? RETURNING id", fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, rows.Err()
}

// ImportRecord returns the destination of an already imported (download, file).
func (r Library) ImportRecord(ctx context.Context, downloadID int64, source string) (string, int64, bool, error) {
	var dest string
	var fileID int64
	ok, err := found(r.s.R().QueryRowContext(ctx, "SELECT dest_path, file_id FROM import_records WHERE download_id = ? AND source_path = ?",
		downloadID, source).Scan(&dest, &fileID))
	return dest, fileID, ok, err
}

// RecordImport remembers an imported (download, file); a repeat is a no-op.
func (r Library) RecordImport(ctx context.Context, downloadID int64, source, dest string, fileID int64) error {
	return r.s.exec(ctx, `INSERT OR IGNORE INTO import_records (download_id, source_path, dest_path, file_id, imported_at)
		VALUES (?, ?, ?, ?, ?)`, downloadID, source, dest, fileID, ms(now()))
}

// FilesBySize lists the library files of exactly size bytes, by id.
func (r Library) FilesBySize(ctx context.Context, size int64) ([]domain.LibraryFile, error) {
	return queryAll(ctx, r.s.R(), scanFile, "SELECT "+fileCols+" FROM library_files WHERE size = ? ORDER BY id", size)
}

// ImportRecord is one file an import brought from a download into the
// library; FileID is 0 for a file without a library record (an extra).
type ImportRecord struct {
	DownloadID   int64
	Source, Dest string
	FileID       int64
}

const importCols = "download_id, source_path, dest_path, file_id"

func scanImport(sc scanner) (ImportRecord, error) {
	var x ImportRecord
	err := sc.Scan(&x.DownloadID, &x.Source, &x.Dest, &x.FileID)
	return x, err
}

// ImportsOfFile lists the imports that brought the library file fileID, by
// download and source; none for 0.
func (r Library) ImportsOfFile(ctx context.Context, fileID int64) ([]ImportRecord, error) {
	return r.importsWhere(ctx, "file_id = ? AND file_id <> 0 ORDER BY download_id, source_path", fileID)
}

// ImportsOfDest lists the imports that brought a library file to a path, by
// download.
func (r Library) ImportsOfDest(ctx context.Context, dest string) ([]ImportRecord, error) {
	return r.importsWhere(ctx, "dest_path = ? AND file_id <> 0 ORDER BY download_id, source_path", dest)
}

// ImportsOfDownload lists every file imported from a download, by source.
func (r Library) ImportsOfDownload(ctx context.Context, downloadID int64) ([]ImportRecord, error) {
	return r.importsWhere(ctx, "download_id = ? ORDER BY source_path", downloadID)
}

// importsWhere lists the import records matching cond, a WHERE clause with
// its ordering and one argument.
func (r Library) importsWhere(ctx context.Context, cond string, arg any) ([]ImportRecord, error) {
	return queryAll(ctx, r.s.R(), scanImport, "SELECT "+importCols+" FROM import_records WHERE "+cond, arg)
}
