// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Command budgetfixture fills a data directory with a library of movies,
// a recycle area and a list of files no item holds, for the footprint
// budget run, and optionally with archived torrents and a book library.
//
//	go run ./scripts/budgetfixture [-torrents n] [-metadata=false] [-books] <data-dir> [count]
//
// count defaults to 5000 movies; -torrents adds n torrent records, each with
// a 50 KiB .torrent file unless -metadata=false; -books adds 500 authors,
// 5,000 works and 10,000 wanted book entries.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

const (
	defaultCount = 5000
	recycled     = 200  // files in the recycle area
	unmapped     = 2000 // files in root folders no item holds
)

// options are the fixture's arguments.
type options struct {
	dir      string
	count    int
	torrents int
	metadata bool
	books    bool
}

const usage = "usage: budgetfixture [-torrents n] [-metadata=false] [-books] <data-dir> [count]"

func main() {
	os.Exit(exitCode(os.Args[1:], os.Stderr))
}

// exitCode fills the data dir the arguments name: 0 on success, 1 when the
// fill failed, 2 for wrong arguments.
func exitCode(args []string, stderr io.Writer) int {
	o, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := run(o); err != nil {
		fmt.Fprintln(stderr, "budgetfixture:", err)
		return 1
	}
	return 0
}

// parseArgs reads the flags, the data dir and the optional movie count.
func parseArgs(args []string) (options, error) {
	o := options{count: defaultCount}
	fs := flag.NewFlagSet("budgetfixture", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.IntVar(&o.torrents, "torrents", 0, "torrent records to add")
	fs.BoolVar(&o.metadata, "metadata", true, "store a .torrent file with each torrent record")
	fs.BoolVar(&o.books, "books", false, "add a book library")
	if err := fs.Parse(args); err != nil || fs.NArg() < 1 || fs.NArg() > 2 || o.torrents < 0 {
		return o, errors.New(usage)
	}
	o.dir = fs.Arg(0)
	if fs.NArg() == 2 {
		n, err := strconv.Atoi(fs.Arg(1))
		if err != nil || n < 1 {
			return o, errors.New("count must be a positive number")
		}
		o.count = n
	}
	return o, nil
}

// run fills the data dir with the movies, the books, then the torrents.
func run(o options) error {
	err := fill(o.dir, o.count, o.books)
	if err == nil && o.torrents > 0 {
		err = addTorrents(o.dir, o.torrents, o.metadata)
	}
	return err
}

// fill migrates a database in dir and adds count movies, a recycle area and
// unmapped files to it, and the book library when books is set.
func fill(dir string, count int, books bool) error {
	ctx := context.Background()
	st, err := store.Open(ctx, dir)
	if err != nil {
		return err
	}
	err = addRecycled(ctx, st.Rules())
	if err == nil {
		err = addUnmapped(ctx, st.Unmapped())
	}
	if cerr := st.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, store.DBFile))
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err = db.Exec(insertMovies, count); err != nil || !books {
		return err
	}
	for _, q := range insertBooks {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

const (
	bookAuthors = 500
	bookWorks   = 5000
)

// insertBooks adds the authors, ten works each, and an ebook and an
// audiobook entry per work.
var insertBooks = []string{
	fmt.Sprintf(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < %d)
INSERT INTO book_authors (ol_id, name, root_folder, path, ebook_profile, audiobook_profile, metadata_profile, added_at)
SELECT 'OL' || i || 'A', 'Fixture Author ' || i, '/media/books', '/media/books/Fixture Author ' || i, 'ebook', 'audiobook', 'standard', 1700000000 + i FROM n`, bookAuthors),
	fmt.Sprintf(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < %d)
INSERT INTO book_works (author_id, ol_id, title, first_year) SELECT 1 + (i - 1) %% %d, 'OL' || i || 'W', 'Fixture Work ' || i, 1950 + i %% 75 FROM n`, bookWorks, bookAuthors),
	`INSERT INTO book_units (work_id, format, monitored) SELECT id, 'ebook', 1 FROM book_works`,
	`INSERT INTO book_units (work_id, format, monitored) SELECT id, 'audiobook', 1 FROM book_works`,
}

const insertMovies = `
WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
INSERT INTO movies (tmdb_id, title, year, profile_key, root_folder, path, file_id, added_at)
SELECT i, 'Fixture Movie ' || i, 1950 + i % 75, 'any', '/media/movies', '/media/movies/Fixture Movie ' || i, i, 1700000000 + i FROM n`

// addRecycled records upgrade replacements whose old files wait in the recycle area.
func addRecycled(ctx context.Context, r store.Rules) error {
	at := time.Unix(1700000000, 0)
	run, err := r.StartRun(ctx, "upgradereplace", "live", at)
	for i := 1; i <= recycled && err == nil; i++ {
		from := fmt.Sprintf("/media/movies/Fixture Movie %d/Fixture Movie %d.mkv", i, i)
		to := fmt.Sprintf("/media/movies/.lootarr-recycle/%d/Fixture Movie %d.mkv", i, i)
		_, err = r.AddAction(ctx, store.RuleAction{RunID: run, RuleID: "upgradereplace", Mode: "live", Candidate: from, Classification: "acted",
			Evidence: map[string]any{"item": fmt.Sprintf("movie:%d", i), "title": fmt.Sprintf("Fixture Movie %d", i), "cause": "upgrade", "size": 1 << 30},
			Undo:     fmt.Sprintf(`{"from":%q,"to":%q}`, from, to), Status: "acted", CreatedAt: at})
	}
	return err
}

// addUnmapped lists files in the movie root folder that no item holds.
func addUnmapped(ctx context.Context, u store.Unmapped) error {
	at := time.Unix(1700000000, 0)
	list := make([]domain.UnmappedEntry, unmapped)
	for i := range list {
		list[i] = domain.UnmappedEntry{Root: "/media/movies", Kind: domain.KindMovie, Size: 1 << 30, ModifiedAt: at, FirstSeen: at, LastSeen: at,
			Path: fmt.Sprintf("/media/movies/Loose Movie %d (2001)/Loose.Movie.%d.2001.1080p.mkv", i, i),
			Suggestions: []domain.Suggestion{{Items: []domain.EventItem{{Ref: domain.ItemRef{Kind: domain.KindMovie, ID: int64(i + 1)}, Title: "Fixture"}},
				Label: "Fixture", Confidence: domain.ConfidenceMedium, Reasons: []string{"title matches"}}}}
	}
	_, err := u.UpsertAll(ctx, list)
	return err
}
