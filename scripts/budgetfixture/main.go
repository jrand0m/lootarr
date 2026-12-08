// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Command budgetfixture fills a data directory with a library of movies
// for the footprint budget run.
//
//	go run ./scripts/budgetfixture <data-dir> [count]   (default 5000 movies)
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/jrand0m/lootarr/internal/store"
)

const defaultCount = 5000

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		fmt.Fprintln(os.Stderr, "usage: budgetfixture <data-dir> [count]")
		os.Exit(2)
	}
	count := defaultCount
	if len(os.Args) == 3 {
		n, err := strconv.Atoi(os.Args[2])
		if err != nil || n < 1 {
			fmt.Fprintln(os.Stderr, "count must be a positive number")
			os.Exit(2)
		}
		count = n
	}
	if err := fill(os.Args[1], count); err != nil {
		fmt.Fprintln(os.Stderr, "budgetfixture:", err)
		os.Exit(1)
	}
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
