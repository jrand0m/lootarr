// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jrand0m/lootarr/internal/affix"
	"github.com/jrand0m/lootarr/internal/domain"
)

// Unmapped stores the media files in root folders that no library file
// record holds (writer: the library scan).
type Unmapped struct{ s *Store }

// Unmapped returns the unmapped-files repository.
func (s *Store) Unmapped() Unmapped { return Unmapped{s} }

// UnmappedQuery filters and pages the unmapped list.
type UnmappedQuery struct {
	Root       string
	Kind       domain.MediaKind
	Confidence string // high | medium | low | none
	Ignored    bool   // list the ignored entries instead of the others
	Folder     string // the folder relative to Root, when HasFolder
	HasFolder  bool
	Q          string // part of the path or of a suggestion, any case
	Cursor     int64  // id of the last row of the previous page
	Limit      int
}

// UnmappedSummary counts the listed and ignored entries.
type UnmappedSummary struct {
	Count        int            `json:"count"`
	Ignored      int            `json:"ignored"`
	ByConfidence map[string]int `json:"byConfidence"` // high | medium | low | none
	Roots        map[string]int `json:"-"`            // listed entries per root folder
}

const unmappedCols = "id, root, kind, path, size, modified_at, first_seen, last_seen, suggestions, ignored"

func scanUnmapped(sc scanner) (domain.UnmappedEntry, error) {
	var e domain.UnmappedEntry
	var kind, sugg string
	var mod, first, last int64
	err := sc.Scan(&e.ID, &e.Root, &kind, &e.Path, &e.Size, &mod, &first, &last, &sugg, &e.Ignored)
	_ = json.Unmarshal([]byte(sugg), &e.Suggestions) // written by this repository
	e.Kind, e.ModifiedAt, e.FirstSeen, e.LastSeen = domain.MediaKind(kind), fromMS(mod), fromMS(first), fromMS(last)
	e.Folder = FolderOf(e.Root, e.Path)
	return e, err
}

// FolderOf is the folder of path relative to root ("" at the top).
func FolderOf(root, path string) string {
	rel, err := filepath.Rel(root, filepath.Dir(path))
	if err != nil || rel == "." {
		return ""
	}
	return rel
}

// Upsert inserts an entry or updates its size, mtime, suggestions and last
// seen time; first seen and the ignored flag stay as they were.
func (r Unmapped) Upsert(ctx context.Context, e domain.UnmappedEntry) (domain.UnmappedEntry, error) {
	out, err := r.UpsertAll(ctx, []domain.UnmappedEntry{e})
	return out[0], err
}

// UpsertAll upserts entries in one transaction and returns them as stored.
func (r Unmapped) UpsertAll(ctx context.Context, list []domain.UnmappedEntry) ([]domain.UnmappedEntry, error) {
	out := slices.Clone(list)
	if len(out) == 0 {
		return out, nil
	}
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		for i := range out {
			if err := upsertUnmapped(ctx, tx, &out[i]); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func upsertUnmapped(ctx context.Context, tx *sql.Tx, e *domain.UnmappedEntry) error {
	if e.Suggestions == nil {
		e.Suggestions = []domain.Suggestion{}
	}
	e.Folder = FolderOf(e.Root, e.Path)
	return tx.QueryRowContext(ctx, `INSERT INTO unmapped_files (root, kind, path, size, modified_at, first_seen, last_seen,
		suggestions, confidence) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (path) DO UPDATE SET root = excluded.root, kind = excluded.kind, size = excluded.size,
		modified_at = excluded.modified_at, last_seen = excluded.last_seen, suggestions = excluded.suggestions,
		confidence = excluded.confidence RETURNING id, ignored, first_seen`,
		e.Root, string(e.Kind), e.Path, e.Size, ms(e.ModifiedAt), ms(e.FirstSeen), ms(e.LastSeen), jsonText(e.Suggestions),
		string(e.Confidence())).Scan(&e.ID, &e.Ignored, new(int64))
}

// Get returns one entry.
func (r Unmapped) Get(ctx context.Context, id int64) (domain.UnmappedEntry, bool, error) {
	return r.one(ctx, "id = ?", id)
}

// ByPath returns the entry of a path.
func (r Unmapped) ByPath(ctx context.Context, path string) (domain.UnmappedEntry, bool, error) {
	return r.one(ctx, "path = ?", path)
}

func (r Unmapped) one(ctx context.Context, where string, arg any) (domain.UnmappedEntry, bool, error) {
	e, err := scanUnmapped(r.s.R().QueryRowContext(ctx, "SELECT "+unmappedCols+" FROM unmapped_files WHERE "+where, arg))
	ok, err := found(err)
	return e, ok, err
}

// ByRoot lists every entry of one root folder, ignored ones included.
func (r Unmapped) ByRoot(ctx context.Context, root string) ([]domain.UnmappedEntry, error) {
	return r.rows(ctx, "SELECT "+unmappedCols+" FROM unmapped_files WHERE root = ? ORDER BY path", root)
}

// Marks lists a root folder's entries without their suggestions: what a
// scan compares with the files it finds.
func (r Unmapped) Marks(ctx context.Context, root string) ([]domain.UnmappedEntry, error) {
	rows, err := r.s.R().QueryContext(ctx, "SELECT id, path, size, modified_at, first_seen, last_seen, ignored FROM unmapped_files WHERE root = ?", root)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.UnmappedEntry
	for rows.Next() {
		var mod, first, last int64
		e := domain.UnmappedEntry{Root: root}
		if err := rows.Scan(&e.ID, &e.Path, &e.Size, &mod, &first, &last, &e.Ignored); err != nil {
			return nil, err
		}
		e.ModifiedAt, e.FirstSeen, e.LastSeen = fromMS(mod), fromMS(first), fromMS(last)
		out = append(out, e)
	}
	return out, rows.Err()
}

// Seen records the size, modification time and last-seen time of entries
// in one transaction; their suggestions stay as they are.
func (r Unmapped) Seen(ctx context.Context, list []domain.UnmappedEntry) error {
	if len(list) == 0 {
		return nil
	}
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		for _, e := range list {
			if _, err := tx.ExecContext(ctx, "UPDATE unmapped_files SET size = ?, modified_at = ?, last_seen = ? WHERE id = ?",
				e.Size, ms(e.ModifiedAt), ms(e.LastSeen), e.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// Delete removes entries; deleting twice is fine.
func (r Unmapped) Delete(ctx context.Context, ids ...int64) error {
	if len(ids) == 0 {
		return nil
	}
	return r.s.execEach(ctx, "DELETE FROM unmapped_files WHERE id = ?", ids)
}

// DeletePath removes the entry of a path, when there is one.
func (r Unmapped) DeletePath(ctx context.Context, path string) error {
	return r.s.exec(ctx, "DELETE FROM unmapped_files WHERE path = ?", path)
}

// SetIgnored hides an entry from the list (and later scans' suggestion
// work), or lists it again.
func (r Unmapped) SetIgnored(ctx context.Context, id int64, ignored bool) error {
	return r.s.exec(ctx, "UPDATE unmapped_files SET ignored = ? WHERE id = ?", ignored, id)
}

// Page lists entries by root folder, then path; the cursor is the id of the
// previous page's last row.
func (r Unmapped) Page(ctx context.Context, q UnmappedQuery) ([]domain.UnmappedEntry, int64, error) {
	where, args := unmappedWhere(q)
	if q.Cursor > 0 {
		where = append(where, "(root, path) > (SELECT root, path FROM unmapped_files WHERE id = ?)")
		args = append(args, q.Cursor)
	}
	args = append(args, q.Limit)
	return r.list(ctx, "SELECT "+unmappedCols+" FROM unmapped_files WHERE "+strings.Join(where, " AND ")+
		" ORDER BY root, path LIMIT ?", q.Limit, args...)
}

// unmappedWhere turns the filters into SQL conditions (pure).
func unmappedWhere(q UnmappedQuery) ([]string, []any) {
	where, args := []string{"ignored = ?"}, []any{q.Ignored}
	add := func(cond string, a ...any) { where, args = append(where, cond), append(args, a...) }
	if q.Root != "" {
		add("root = ?", q.Root)
	}
	if q.Kind != "" {
		add("kind = ?", string(q.Kind))
	}
	if q.Confidence != "" {
		add("confidence = ?", strings.TrimPrefix(q.Confidence, "none"))
	}
	if q.HasFolder {
		add("instr(substr(path, length(root) + 2 + ?), ?) = 0 AND substr(path, 1, length(root) + 1 + ?) = root || ? || ?",
			folderLen(q.Folder), sep, folderLen(q.Folder), sep, folderPrefix(q.Folder))
	}
	if q.Q != "" {
		needle := strings.ToLower(q.Q)
		add("(instr(lower(path), ?) > 0 OR instr(lower(suggestions), ?) > 0)", needle, needle)
	}
	return where, args
}

const sep = string(filepath.Separator)

// folderPrefix is the part of a path after its root and separator that puts
// a file in folder ("" for the top of the root).
func folderPrefix(folder string) string { return affix.Suffix(folder, sep) }

// folderLen counts characters, as SQLite does.
func folderLen(folder string) int { return utf8.RuneCountInString(folderPrefix(folder)) }

func (r Unmapped) list(ctx context.Context, q string, limit int, args ...any) ([]domain.UnmappedEntry, int64, error) {
	out, err := r.rows(ctx, q, args...)
	var next int64
	if limit > 0 && len(out) == limit {
		next = out[len(out)-1].ID
	}
	return out, next, err
}

// rows reads the entries a query selects.
func (r Unmapped) rows(ctx context.Context, q string, args ...any) ([]domain.UnmappedEntry, error) {
	rows, err := r.s.R().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.UnmappedEntry{}
	for rows.Next() {
		e, err := scanUnmapped(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Summary counts the entries by confidence and root folder.
func (r Unmapped) Summary(ctx context.Context) (UnmappedSummary, error) {
	s := UnmappedSummary{ByConfidence: map[string]int{"high": 0, "medium": 0, "low": 0, "none": 0}, Roots: map[string]int{}}
	rows, err := r.s.R().QueryContext(ctx, "SELECT root, confidence, ignored, count(*) FROM unmapped_files GROUP BY root, confidence, ignored")
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var root, conf string
		var ignored bool
		var n int
		if err := rows.Scan(&root, &conf, &ignored, &n); err != nil {
			return s, err
		}
		if ignored {
			s.Ignored += n
			continue
		}
		s.Count += n
		s.Roots[root] += n
		s.ByConfidence[cmp.Or(conf, "none")] += n
	}
	return s, rows.Err()
}

// EachPath streams the path of every library file record.
func (r Library) EachPath(ctx context.Context, fn func(path string)) error {
	rows, err := r.s.R().QueryContext(ctx, "SELECT path FROM library_files")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return err
		}
		fn(p)
	}
	return rows.Err()
}
