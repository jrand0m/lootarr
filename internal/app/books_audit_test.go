// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/books"
)

// automaticBookPath is one thing the books module does on its own: the test
// file that covers it must check its log line and its history event.
type automaticBookPath struct {
	name, test, log, event string
}

var automaticBookPaths = []automaticBookPath{
	{books.RefreshJob, "../books/refresh_test.go", "books: refreshed author", "EvItemAdded"},
	{books.ReleaseJob, "../books/refresh_test.go", "books: work released", "EvItemAvailable"},
	{"search", "../bookauto/bookauto_test.go", "books: search", "EvSearchCompleted"},
	{"bundled search", "../bookauto/bookauto_test.go", "books: bundled search", "EvSearchBundled"},
	{"import", "../importer/book_test.go", "import: book", "EvImportCompleted"},
}

// Every job the books module schedules, and every automatic path, has a test
// that checks what it logs and what it records in History; adding a job
// without one fails here.
func TestEveryAutomaticBookPathIsCovered(t *testing.T) {
	var a App
	for _, j := range a.bookJobs() {
		if !slices.ContainsFunc(automaticBookPaths, func(p automaticBookPath) bool { return p.name == j.Name }) {
			t.Errorf("book job %s has no covering test listed", j.Name)
		}
	}
	for _, p := range automaticBookPaths {
		body, err := os.ReadFile(filepath.FromSlash(p.test))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), p.log) || !strings.Contains(string(body), p.event) {
			t.Errorf("%s: %s checks neither its log line %q nor its event %s", p.name, p.test, p.log, p.event)
		}
	}
}
