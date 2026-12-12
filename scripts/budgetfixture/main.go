// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Command budgetfixture fills a data directory with a library of movies
// for the footprint budget run, and optionally with archived torrents.
//
//	go run ./scripts/budgetfixture [-torrents n] [-metadata=false] <data-dir> [count]
//
// count defaults to 5000 movies; -torrents adds n torrent records, each with
// a 50 KiB .torrent file unless -metadata=false.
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

	"github.com/jrand0m/lootarr/internal/store"
)

const defaultCount = 5000

// options are the fixture's arguments.
type options struct {
	dir      string
	count    int
	torrents int
	metadata bool
}

const usage = "usage: budgetfixture [-torrents n] [-metadata=false] <data-dir> [count]"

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

// run fills the data dir with the movies, then the torrents.
func run(o options) error {
	err := fill(o.dir, o.count)
	if err == nil && o.torrents > 0 {
		err = addTorrents(o.dir, o.torrents, o.metadata)
	}
	return err
}

// fill migrates a database in dir and adds count movies to it.
func fill(dir string, count int) error {
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		return err
	}
	if err := st.Close(); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, store.DBFile))
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(insertMovies, count)
	return err
}

const insertMovies = `
WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
INSERT INTO movies (tmdb_id, title, year, profile_key, root_folder, path, file_id, added_at)
SELECT i, 'Fixture Movie ' || i, 1950 + i % 75, 'any', '/media/movies', '/media/movies/Fixture Movie ' || i, i, 1700000000 + i FROM n`
