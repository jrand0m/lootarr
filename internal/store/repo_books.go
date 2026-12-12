// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Books stores authors, works, units, editions, file links, metadata
// profiles and blocked imports (single writer: the books module).
type Books struct{ s *Store }

// Books returns the books repository.
func (s *Store) Books() Books { return Books{s} }

// NewWork is a work to write with the units it starts with.
type NewWork struct {
	Work  domain.Work
	Units []domain.BookUnit
}

// FormatCount counts an author's wanted units of one format and those with a file.
type FormatCount struct {
	Wanted int `json:"wanted"`
	Have   int `json:"have"`
}

// AuthorRow is an author with the counts of the library list.
type AuthorRow struct {
	domain.Author
	Ebook     FormatCount
	Audiobook FormatCount
	SizeBytes int64
}

// UnitView is a unit with its work and author.
type UnitView struct {
	Author domain.Author
	Work   domain.Work
	Unit   domain.BookUnit
}

// PendingImport is a blocked book import waiting for the owner; candidates
// and files are JSON written by the books module.
type PendingImport struct {
	DownloadID int64
	UnitID     int64
	Reason     string
	Candidates []byte
	Files      []byte
	CreatedAt  time.Time
}

// ErrBuiltin is returned when a write would change a built-in profile.
var ErrBuiltin = errors.New("built-in profiles cannot be changed or removed")

// InUseError is returned when a metadata profile still has authors.
type InUseError struct{ Authors int }

func (e InUseError) Error() string {
	return fmt.Sprintf("the profile is used by %d authors", e.Authors)
}

const bookAuthorCols = `a.id, a.ol_id, a.name, a.sort_name, a.root_folder, a.path, a.ebook_profile, a.audiobook_profile,
	a.metadata_profile, a.new_works, a.monitored, a.tags, a.added_at, a.refreshed_at, a.next_refresh`

func bookAuthorDest(a *domain.Author, tags *string, times *[3]int64) []any {
	return []any{&a.ID, &a.OLID, &a.Name, &a.SortName, &a.RootFolder, &a.Path, &a.EbookProfile, &a.AudiobookProfile,
		&a.MetadataProfile, &a.NewWorks, &a.Monitored, tags, &times[0], &times[1], &times[2]}
}

func finishAuthor(a *domain.Author, tags string, times [3]int64) {
	a.Tags, a.AddedAt, a.RefreshedAt, a.NextRefresh = jsonList(tags), fromMS(times[0]), fromMS(times[1]), fromMS(times[2])
}

func scanBookAuthor(sc scanner) (domain.Author, error) {
	var a domain.Author
	var tags string
	var times [3]int64
	err := sc.Scan(bookAuthorDest(&a, &tags, &times)...)
	finishAuthor(&a, tags, times)
	return a, err
}

const bookWorkCols = `w.id, w.author_id, w.ol_id, w.local, w.title, w.sort_title, w.first_year, w.publish_date, w.series,
	w.series_position, w.collection, w.languages, w.pages, w.cover_id, w.other_authors, w.alias_of, w.editions_fetched_at`

type workScan struct {
	langs, others string
	date          sql.NullInt64
	fetched       int64
}

func bookWorkDest(w *domain.Work, x *workScan) []any {
	return []any{&w.ID, &w.AuthorID, &w.OLID, &w.Local, &w.Title, &w.SortTitle, &w.FirstYear, &x.date, &w.Series,
		&w.SeriesPosition, &w.Collection, &x.langs, &w.Pages, &w.CoverID, &x.others, &w.AliasOf, &x.fetched}
}

func finishWork(w *domain.Work, x workScan) {
	w.PublishDate, w.Languages, w.OtherAuthors, w.EditionsFetchedAt = ptrMS(x.date), jsonList(x.langs), jsonList(x.others), fromMS(x.fetched)
}

func scanBookWork(sc scanner) (domain.Work, error) {
	var w domain.Work
	var x workScan
	err := sc.Scan(bookWorkDest(&w, &x)...)
	finishWork(&w, x)
	return w, err
}

const bookUnitCols = `u.id, u.work_id, u.format, u.wanted, u.monitored, u.pin_reason, u.edition_id, u.available_published`

func bookUnitDest(u *domain.BookUnit) []any {
	return []any{&u.ID, &u.WorkID, &u.Format, &u.Wanted, &u.Monitored, &u.Pin, &u.EditionID, &u.AvailablePublished}
}

func scanBookUnit(sc scanner) (domain.BookUnit, error) {
	var u domain.BookUnit
	return u, sc.Scan(bookUnitDest(&u)...)
}

const unitViewFrom = " FROM book_units u JOIN book_works w ON w.id = u.work_id JOIN book_authors a ON a.id = w.author_id"

func scanUnitView(sc scanner) (UnitView, error) {
	var v UnitView
	var tags string
	var times [3]int64
	var x workScan
	dest := append(bookAuthorDest(&v.Author, &tags, &times), bookWorkDest(&v.Work, &x)...)
	err := sc.Scan(append(dest, bookUnitDest(&v.Unit)...)...)
	finishAuthor(&v.Author, tags, times)
	finishWork(&v.Work, x)
	return v, err
}

const editionCols = `id, work_id, ol_id, local, isbn10, isbn13, asin, format, language, publisher, publish_date, pages,
	duration_sec, narrator`

func scanEdition(sc scanner) (domain.Edition, error) {
	var e domain.Edition
	var date sql.NullInt64
	err := sc.Scan(&e.ID, &e.WorkID, &e.OLID, &e.Local, &e.ISBN10, &e.ISBN13, &e.ASIN, &e.Format, &e.Language,
		&e.Publisher, &date, &e.Pages, &e.DurationSec, &e.Narrator)
	e.PublishDate = ptrMS(date)
	return e, err
}

// ── authors ──────────────────────────────────────────────────────────────────

// AddAuthor inserts an author with works and units in one transaction, keyed
// by Open Library id; a known id returns the stored author with created=false.
func (r Books) AddAuthor(ctx context.Context, a domain.Author, works []NewWork) (domain.Author, bool, error) {
	var created bool
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO book_authors (ol_id, name, sort_name, root_folder, path, ebook_profile,
			audiobook_profile, metadata_profile, new_works, monitored, tags, added_at, refreshed_at, next_refresh)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (ol_id) DO NOTHING`,
			a.OLID, a.Name, a.SortName, a.RootFolder, a.Path, a.EbookProfile, a.AudiobookProfile, a.MetadataProfile,
			string(a.NewWorks), a.Monitored, jsonText(a.Tags), ms(a.AddedAt), ms(a.RefreshedAt), ms(a.NextRefresh))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return nil
		}
		created = true
		id, _ := res.LastInsertId()
		return upsertWorks(ctx, tx, id, works)
	})
	if err != nil {
		return domain.Author{}, false, err
	}
	out, _, err := r.AuthorByOLID(ctx, a.OLID)
	return out, created, err
}

// UpdateAuthor writes an author's metadata and settings.
func (r Books) UpdateAuthor(ctx context.Context, a domain.Author) error {
	return r.s.exec(ctx, `UPDATE book_authors SET name = ?, sort_name = ?, root_folder = ?, path = ?, ebook_profile = ?,
		audiobook_profile = ?, metadata_profile = ?, new_works = ?, monitored = ?, tags = ? WHERE id = ?`,
		a.Name, a.SortName, a.RootFolder, a.Path, a.EbookProfile, a.AudiobookProfile, a.MetadataProfile,
		string(a.NewWorks), a.Monitored, jsonText(a.Tags), a.ID)
}

// Author returns an author by id.
func (r Books) Author(ctx context.Context, id int64) (domain.Author, bool, error) {
	return queryOne(ctx, r.s.R(), scanBookAuthor, "SELECT "+bookAuthorCols+" FROM book_authors a WHERE a.id = ?", id)
}

// AuthorByOLID returns the author with an Open Library id.
func (r Books) AuthorByOLID(ctx context.Context, olid string) (domain.Author, bool, error) {
	return queryOne(ctx, r.s.R(), scanBookAuthor, "SELECT "+bookAuthorCols+" FROM book_authors a WHERE a.ol_id = ?", olid)
}

// ListAuthors pages authors by ascending id after cursor with their
// per-format counts and file sizes in one grouped query; next is 0 on the
// last page.
func (r Books) ListAuthors(ctx context.Context, cursor int64, limit int) ([]AuthorRow, int64, error) {
	rows, err := queryAll(ctx, r.s.R(), scanAuthorRow, "SELECT "+bookAuthorCols+`,
		COUNT(CASE WHEN u.format = 'ebook' AND u.wanted = 1 THEN 1 END),
		COUNT(DISTINCT CASE WHEN u.format = 'ebook' AND f.file_id IS NOT NULL THEN u.id END),
		COUNT(CASE WHEN u.format = 'audiobook' AND u.wanted = 1 THEN 1 END),
		COUNT(DISTINCT CASE WHEN u.format = 'audiobook' AND f.file_id IS NOT NULL THEN u.id END),
		COALESCE(SUM(l.size), 0)
		FROM book_authors a
		LEFT JOIN book_works w ON w.author_id = a.id AND w.alias_of = 0
		LEFT JOIN book_units u ON u.work_id = w.id
		LEFT JOIN book_files f ON f.unit_id = u.id
		LEFT JOIN library_files l ON l.id = f.file_id
		WHERE a.id > ? GROUP BY a.id ORDER BY a.id LIMIT ?`, cursor, limit)
	var next int64
	if len(rows) == limit && limit > 0 {
		next = rows[len(rows)-1].ID
	}
	return rows, next, err
}

func scanAuthorRow(sc scanner) (AuthorRow, error) {
	var row AuthorRow
	var tags string
	var times [3]int64
	dest := append(bookAuthorDest(&row.Author, &tags, &times), &row.Ebook.Wanted, &row.Ebook.Have,
		&row.Audiobook.Wanted, &row.Audiobook.Have, &row.SizeBytes)
	err := sc.Scan(dest...)
	finishAuthor(&row.Author, tags, times)
	return row, err
}

// EachAuthor streams every author in id order.
func (r Books) EachAuthor(ctx context.Context, fn func(domain.Author) error) error {
	return eachRow(ctx, r.s.R(), scanBookAuthor, fn, "SELECT "+bookAuthorCols+" FROM book_authors a ORDER BY a.id")
}

// DeleteAuthor removes an author with its works, units, editions and file
// links; the library files stay. Twice is fine.
func (r Books) DeleteAuthor(ctx context.Context, id int64) error {
	return r.s.exec(ctx, "DELETE FROM book_authors WHERE id = ?", id)
}

// DueForRefresh lists up to limit authors whose next refresh is at or before
// now, soonest first.
func (r Books) DueForRefresh(ctx context.Context, now time.Time, limit int) ([]domain.Author, error) {
	return queryAll(ctx, r.s.R(), scanBookAuthor, "SELECT "+bookAuthorCols+
		" FROM book_authors a WHERE a.next_refresh <= ? ORDER BY a.next_refresh, a.id LIMIT ?", ms(now), limit)
}

// MarkRefreshed records a refresh and when the next one is due.
func (r Books) MarkRefreshed(ctx context.Context, id int64, at, next time.Time) error {
	return r.s.exec(ctx, "UPDATE book_authors SET refreshed_at = ?, next_refresh = ? WHERE id = ?", ms(at), ms(next), id)
}

// ProfileUse counts the authors that use a metadata profile.
func (r Books) ProfileUse(ctx context.Context, key string) (int, error) {
	return profileUse(ctx, r.s.R(), key)
}

func profileUse(ctx context.Context, q sqlRunner, key string) (n int, err error) {
	err = q.QueryRowContext(ctx, "SELECT COUNT(*) FROM book_authors WHERE metadata_profile = ?", key).Scan(&n)
	return n, err
}

// ── works ────────────────────────────────────────────────────────────────────

// upsertWorks writes work metadata by Open Library id and inserts the units
// a work does not have yet; monitoring of existing units stays.
func upsertWorks(ctx context.Context, tx *sql.Tx, authorID int64, works []NewWork) error {
	for _, nw := range works {
		w := nw.Work
		var id int64
		err := tx.QueryRowContext(ctx, `INSERT INTO book_works (author_id, ol_id, title, sort_title, first_year, publish_date,
			series, series_position, collection, languages, pages, cover_id, other_authors) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (author_id, ol_id) WHERE ol_id <> '' DO UPDATE SET title = excluded.title, sort_title = excluded.sort_title,
			first_year = excluded.first_year, publish_date = excluded.publish_date, series = excluded.series,
			series_position = excluded.series_position, collection = excluded.collection, languages = excluded.languages,
			pages = excluded.pages, cover_id = excluded.cover_id, other_authors = excluded.other_authors RETURNING id`,
			authorID, w.OLID, w.Title, w.SortTitle, w.FirstYear, nullMS(w.PublishDate), w.Series, w.SeriesPosition,
			w.Collection, jsonText(w.Languages), w.Pages, w.CoverID, jsonText(w.OtherAuthors)).Scan(&id)
		if err != nil {
			return err
		}
		if err := insertUnits(ctx, tx, id, nw.Units); err != nil {
			return err
		}
	}
	return nil
}

func insertUnits(ctx context.Context, tx *sql.Tx, workID int64, units []domain.BookUnit) error {
	for _, u := range units {
		if _, err := tx.ExecContext(ctx, `INSERT INTO book_units (work_id, format, wanted, monitored, pin_reason)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (work_id, format) DO NOTHING`,
			workID, string(u.Format), u.Wanted, u.Monitored, string(u.Pin)); err != nil {
			return err
		}
	}
	return nil
}

// SyncWorks inserts new works with their units and updates changed ones in
// one transaction; local works and aliases are never removed.
func (r Books) SyncWorks(ctx context.Context, authorID int64, works []NewWork) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error { return upsertWorks(ctx, tx, authorID, works) })
}

// AddLocalWork inserts a work that has no Open Library id, with its units.
func (r Books) AddLocalWork(ctx context.Context, nw NewWork) (domain.Work, error) {
	var id int64
	w := nw.Work
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO book_works (author_id, local, title, sort_title, first_year, publish_date,
			series, series_position, languages, other_authors) VALUES (?, 1, ?, ?, ?, ?, ?, ?, ?, ?)`, w.AuthorID, w.Title,
			w.SortTitle, w.FirstYear, nullMS(w.PublishDate), w.Series, w.SeriesPosition, jsonText(w.Languages), jsonText(w.OtherAuthors))
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return insertUnits(ctx, tx, id, nw.Units)
	})
	if err != nil {
		return domain.Work{}, err
	}
	out, _, err := r.Work(ctx, id)
	return out, err
}

const workOrder = " ORDER BY w.first_year = 0, w.first_year, w.sort_title, w.title, w.id"

// Works lists an author's works (aliases included) by first year, unknown
// last, then sort title.
func (r Books) Works(ctx context.Context, authorID int64) ([]domain.Work, error) {
	return queryAll(ctx, r.s.R(), scanBookWork, "SELECT "+bookWorkCols+" FROM book_works w WHERE w.author_id = ?"+workOrder, authorID)
}

// Work returns a work by id.
func (r Books) Work(ctx context.Context, id int64) (domain.Work, bool, error) {
	return queryOne(ctx, r.s.R(), scanBookWork, "SELECT "+bookWorkCols+" FROM book_works w WHERE w.id = ?", id)
}

// WorkByOLID returns the work with an Open Library id under any author.
func (r Books) WorkByOLID(ctx context.Context, olid string) (domain.Work, bool, error) {
	return queryOne(ctx, r.s.R(), scanBookWork, "SELECT "+bookWorkCols+" FROM book_works w WHERE w.ol_id = ? ORDER BY w.id LIMIT 1", olid)
}

// MergeWork moves a work's units, file links and editions into another work
// of the same library in one transaction and keeps the source as an alias of
// the target, so a refresh does not create it again.
func (r Books) MergeWork(ctx context.Context, from, into int64) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range mergeSteps {
			if _, err := tx.ExecContext(ctx, q, sql.Named("from", from), sql.Named("into", into)); err != nil {
				return err
			}
		}
		return nil
	})
}

// mergeSteps: units the target lacks move whole; for units it has, the file
// links (and the library files' unit) move to the target's unit and its
// wanted and monitored flags are kept when the source had them.
var mergeSteps = []string{
	`UPDATE book_units SET work_id = :into WHERE work_id = :from
		AND format NOT IN (SELECT format FROM book_units WHERE work_id = :into)`,
	`UPDATE book_units AS t SET wanted = MAX(t.wanted, s.wanted), monitored = MAX(t.monitored, s.monitored)
		FROM book_units s WHERE s.work_id = :from AND t.work_id = :into AND t.format = s.format`,
	`UPDATE library_files AS l SET item_id = t.id FROM book_files f, book_units s, book_units t
		WHERE l.id = f.file_id AND f.unit_id = s.id AND s.work_id = :from AND t.work_id = :into AND t.format = s.format`,
	`UPDATE OR IGNORE book_files AS f SET unit_id = t.id FROM book_units s, book_units t
		WHERE f.unit_id = s.id AND s.work_id = :from AND t.work_id = :into AND t.format = s.format`,
	`DELETE FROM book_units WHERE work_id = :from`,
	`UPDATE OR IGNORE book_editions SET work_id = :into WHERE work_id = :from`,
	`UPDATE book_works SET alias_of = :into WHERE id = :from`,
}

// ── editions ─────────────────────────────────────────────────────────────────

// SetEditions replaces a work's provider editions and records when they were
// fetched; local editions stay.
func (r Books) SetEditions(ctx context.Context, workID int64, eds []domain.Edition, at time.Time) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM book_editions WHERE work_id = ? AND local = 0", workID); err != nil {
			return err
		}
		for _, e := range eds {
			e.WorkID, e.Local = workID, false
			if err := insertEdition(ctx, tx, e); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, "UPDATE book_works SET editions_fetched_at = ? WHERE id = ?", ms(at), workID)
		return err
	})
}

func insertEdition(ctx context.Context, tx *sql.Tx, e domain.Edition) error {
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO book_editions (work_id, ol_id, local, isbn10, isbn13, asin, format,
		language, publisher, publish_date, pages, duration_sec, narrator) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.WorkID, e.OLID, e.Local, e.ISBN10, e.ISBN13, e.ASIN, string(e.Format), e.Language, e.Publisher,
		nullMS(e.PublishDate), e.Pages, e.DurationSec, e.Narrator)
	return err
}

// AddEdition inserts one edition (a local one, or one found by ISBN).
func (r Books) AddEdition(ctx context.Context, e domain.Edition) (domain.Edition, error) {
	err := r.s.Write(ctx, func(tx *sql.Tx) error { return insertEdition(ctx, tx, e) })
	if err != nil {
		return domain.Edition{}, err
	}
	out, _, err := queryOne(ctx, r.s.R(), scanEdition, "SELECT "+editionCols+
		" FROM book_editions WHERE work_id = ? AND (ol_id = ? AND ol_id <> '' OR local = 1 AND ol_id = '') ORDER BY id DESC LIMIT 1",
		e.WorkID, e.OLID)
	return out, err
}

// Editions lists a work's editions in insertion order.
func (r Books) Editions(ctx context.Context, workID int64) ([]domain.Edition, error) {
	return queryAll(ctx, r.s.R(), scanEdition, "SELECT "+editionCols+" FROM book_editions WHERE work_id = ? ORDER BY id", workID)
}

// EditionByISBN finds an edition by its ISBN-10 or ISBN-13.
func (r Books) EditionByISBN(ctx context.Context, isbn string) (domain.Edition, bool, error) {
	return queryOne(ctx, r.s.R(), scanEdition, "SELECT "+editionCols+
		" FROM book_editions WHERE isbn13 = ?1 OR isbn10 = ?1 ORDER BY id LIMIT 1", isbn)
}

// ── units ────────────────────────────────────────────────────────────────────

// Units lists a work's units, ebook first.
func (r Books) Units(ctx context.Context, workID int64) ([]domain.BookUnit, error) {
	return queryAll(ctx, r.s.R(), scanBookUnit, "SELECT "+bookUnitCols+" FROM book_units u WHERE u.work_id = ? ORDER BY u.format = 'audiobook', u.id", workID)
}

// AuthorUnits lists the units of every live work of an author.
func (r Books) AuthorUnits(ctx context.Context, authorID int64) ([]domain.BookUnit, error) {
	return queryAll(ctx, r.s.R(), scanBookUnit, authorUnitsSQL, authorID)
}

const authorUnitsSQL = "SELECT " + bookUnitCols +
	" FROM book_units u JOIN book_works w ON w.id = u.work_id WHERE w.author_id = ? AND w.alias_of = 0 ORDER BY u.id"

// Unit returns a unit by id.
func (r Books) Unit(ctx context.Context, id int64) (domain.BookUnit, bool, error) {
	return queryOne(ctx, r.s.R(), scanBookUnit, "SELECT "+bookUnitCols+" FROM book_units u WHERE u.id = ?", id)
}

// UnitView returns a unit with its work and author.
func (r Books) UnitView(ctx context.Context, id int64) (UnitView, bool, error) {
	return queryOne(ctx, r.s.R(), scanUnitView, "SELECT "+bookAuthorCols+", "+bookWorkCols+", "+bookUnitCols+unitViewFrom+" WHERE u.id = ?", id)
}

// SetUnitsMonitored sets monitoring and the pin reason of units; it returns
// how many changed.
func (r Books) SetUnitsMonitored(ctx context.Context, ids []int64, monitored bool, pin domain.PinReason) (int, error) {
	return r.s.setMonitored(ctx, "book_units", ids, monitored, pin)
}

// SetWanted sets which formats of a work are wanted, creating the units it
// lacks (unmonitored).
func (r Books) SetWanted(ctx context.Context, workID int64, formats map[domain.BookFormat]bool) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		for f, on := range formats {
			if _, err := tx.ExecContext(ctx, `INSERT INTO book_units (work_id, format, wanted) VALUES (?, ?, ?)
				ON CONFLICT (work_id, format) DO UPDATE SET wanted = excluded.wanted`, workID, string(f), on); err != nil {
				return err
			}
		}
		return nil
	})
}

// PendingAvailability streams monitored, wanted units of works published at
// or before now whose item.available has not been published yet.
func (r Books) PendingAvailability(ctx context.Context, now time.Time, fn func(domain.BookUnit) error) error {
	return eachRow(ctx, r.s.R(), scanBookUnit, fn, "SELECT "+bookUnitCols+` FROM book_units u JOIN book_works w ON w.id = u.work_id
		WHERE u.available_published = 0 AND u.monitored = 1 AND u.wanted = 1 AND w.alias_of = 0
		AND w.publish_date IS NOT NULL AND w.publish_date <= ? ORDER BY u.id`, ms(now))
}

// MarkAvailable records item.available as published for units.
func (r Books) MarkAvailable(ctx context.Context, ids []int64) error {
	return r.s.execEach(ctx, "UPDATE book_units SET available_published = 1 WHERE id = ?", ids)
}

// EachWantedUnit streams every wanted unit of a live work with its work and
// author.
func (r Books) EachWantedUnit(ctx context.Context, fn func(UnitView) error) error {
	return eachRow(ctx, r.s.R(), scanUnitView, fn, "SELECT "+bookAuthorCols+", "+bookWorkCols+", "+bookUnitCols+unitViewFrom+
		" WHERE u.wanted = 1 AND w.alias_of = 0 ORDER BY u.id")
}

// Upcoming lists the wanted units of works published in [from, to], by date.
func (r Books) Upcoming(ctx context.Context, from, to time.Time) ([]UnitView, error) {
	return queryAll(ctx, r.s.R(), scanUnitView, "SELECT "+bookAuthorCols+", "+bookWorkCols+", "+bookUnitCols+unitViewFrom+
		" WHERE u.wanted = 1 AND w.alias_of = 0 AND w.publish_date BETWEEN ? AND ? ORDER BY w.publish_date, u.id", ms(from), ms(to))
}

// ── files ────────────────────────────────────────────────────────────────────

// SetUnitFiles replaces the library files linked to a unit.
func (r Books) SetUnitFiles(ctx context.Context, unitID int64, files []domain.BookFile) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM book_files WHERE unit_id = ?", unitID); err != nil {
			return err
		}
		for _, f := range files {
			if _, err := tx.ExecContext(ctx, `INSERT INTO book_files (file_id, unit_id, edition_id, part) VALUES (?, ?, ?, ?)
				ON CONFLICT (file_id) DO UPDATE SET unit_id = excluded.unit_id, edition_id = excluded.edition_id, part = excluded.part`,
				f.FileID, unitID, f.EditionID, f.Part); err != nil {
				return err
			}
		}
		return nil
	})
}

func scanBookFile(sc scanner) (domain.BookFile, error) {
	var f domain.BookFile
	return f, sc.Scan(&f.FileID, &f.UnitID, &f.EditionID, &f.Part)
}

// UnitFiles lists the files linked to a unit in part order.
func (r Books) UnitFiles(ctx context.Context, unitID int64) ([]domain.BookFile, error) {
	return queryAll(ctx, r.s.R(), scanBookFile, "SELECT file_id, unit_id, edition_id, part FROM book_files WHERE unit_id = ? ORDER BY part", unitID)
}

// ── metadata profiles ────────────────────────────────────────────────────────

const metaProfileCols = "key, name, min_pages, languages, exclude_collections, builtin"

func scanMetaProfile(sc scanner) (domain.BookMetadataProfile, error) {
	var p domain.BookMetadataProfile
	var langs string
	err := sc.Scan(&p.Key, &p.Name, &p.MinPages, &langs, &p.ExcludeCollections, &p.Builtin)
	p.Languages = jsonList(langs)
	return p, err
}

// MetadataProfiles lists every metadata profile by key.
func (r Books) MetadataProfiles(ctx context.Context) ([]domain.BookMetadataProfile, error) {
	return queryAll(ctx, r.s.R(), scanMetaProfile, "SELECT "+metaProfileCols+" FROM book_metadata_profiles ORDER BY key")
}

// MetadataProfile returns one metadata profile.
func (r Books) MetadataProfile(ctx context.Context, key string) (domain.BookMetadataProfile, bool, error) {
	return queryOne(ctx, r.s.R(), scanMetaProfile, "SELECT "+metaProfileCols+" FROM book_metadata_profiles WHERE key = ?", key)
}

// PutMetadataProfile creates or updates a custom metadata profile; built-ins
// answer ErrBuiltin.
func (r Books) PutMetadataProfile(ctx context.Context, p domain.BookMetadataProfile) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO book_metadata_profiles (key, name, min_pages, languages, exclude_collections)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (key) DO UPDATE SET name = excluded.name, min_pages = excluded.min_pages,
			languages = excluded.languages, exclude_collections = excluded.exclude_collections WHERE builtin = 0`,
			p.Key, p.Name, p.MinPages, jsonText(p.Languages), p.ExcludeCollections)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrBuiltin
		}
		return nil
	})
}

// DeleteMetadataProfile removes a custom metadata profile no author uses;
// built-ins answer ErrBuiltin and used ones an InUseError.
func (r Books) DeleteMetadataProfile(ctx context.Context, key string) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		var builtin bool
		if err := tx.QueryRowContext(ctx, "SELECT builtin FROM book_metadata_profiles WHERE key = ?", key).Scan(&builtin); err != nil {
			_, err = found(err)
			return err
		}
		if builtin {
			return ErrBuiltin
		}
		n, err := profileUse(ctx, tx, key)
		if err != nil {
			return err
		}
		if n > 0 {
			return InUseError{Authors: n}
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM book_metadata_profiles WHERE key = ?", key)
		return err
	})
}

// ── pending imports ──────────────────────────────────────────────────────────

// PutPending stores (or replaces) the blocked import of a download.
func (r Books) PutPending(ctx context.Context, p PendingImport) error {
	return r.s.exec(ctx, `INSERT INTO book_pending_imports (download_id, unit_id, reason, candidates, files, created_at)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (download_id) DO UPDATE SET unit_id = excluded.unit_id, reason = excluded.reason,
		candidates = excluded.candidates, files = excluded.files, created_at = excluded.created_at`,
		p.DownloadID, p.UnitID, p.Reason, string(p.Candidates), string(p.Files), ms(p.CreatedAt))
}

func scanPending(sc scanner) (PendingImport, error) {
	var p PendingImport
	var cands, files string
	var at int64
	err := sc.Scan(&p.DownloadID, &p.UnitID, &p.Reason, &cands, &files, &at)
	p.Candidates, p.Files, p.CreatedAt = []byte(cands), []byte(files), fromMS(at)
	return p, err
}

// Pending returns the blocked import of a download.
func (r Books) Pending(ctx context.Context, downloadID int64) (PendingImport, bool, error) {
	return queryOne(ctx, r.s.R(), scanPending, `SELECT download_id, unit_id, reason, candidates, files, created_at
		FROM book_pending_imports WHERE download_id = ?`, downloadID)
}

// DropPending removes the blocked import of a download; twice is fine.
func (r Books) DropPending(ctx context.Context, downloadID int64) error {
	return r.s.exec(ctx, "DELETE FROM book_pending_imports WHERE download_id = ?", downloadID)
}
