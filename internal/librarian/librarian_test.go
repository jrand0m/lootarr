// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/testkit"
	"github.com/jrand0m/lootarr/internal/unmapped"
)

// fakeAdopter answers adoptions with a fixed outcome and records them.
type fakeAdopter struct {
	mu   sync.Mutex
	reqs []importer.AdoptRequest
	res  importer.AdoptResult
}

func (f *fakeAdopter) Adopt(_ context.Context, req importer.AdoptRequest) importer.AdoptResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, req)
	res := f.res
	if res.Outcome == importer.AdoptAdopted && res.Items == nil {
		for _, r := range req.Items {
			res.Items = append(res.Items, domain.EventItem{Ref: r, Title: "Dockside"})
		}
	}
	return res
}

// fixture is a librarian over a real store, temp root folders and fakes.
type fixture struct {
	t         *testing.T
	svc       *Service
	movies    string
	tv        string
	books     string
	tracked   []string
	downloads []string
	catalog   unmapped.Catalog
	bus       *testkit.Recorder
	log       *bytes.Buffer
	adopter   *fakeAdopter
	now       time.Time
	job       *domain.JobState
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base := t.TempDir()
	f := &fixture{t: t, movies: filepath.Join(base, "movies"), tv: filepath.Join(base, "tv"), books: filepath.Join(base, "books"),
		bus: &testkit.Recorder{}, log: &bytes.Buffer{}, adopter: &fakeAdopter{res: importer.AdoptResult{Outcome: importer.AdoptAdopted}},
		now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	f.catalog = unmapped.Catalog{Movies: []domain.Movie{{ID: 1, Title: "Dockside", Year: 2026}}}
	st := testkit.Store(t)
	f.svc = New(Deps{
		Entries: st.Unmapped(),
		Tracked: func(_ context.Context, fn func(string)) error {
			for _, p := range f.tracked {
				fn(p)
			}
			return nil
		},
		Roots: func() []Root {
			return []Root{{f.movies, domain.KindMovie}, {f.tv, domain.KindTV}, {f.books, domain.KindBook}}
		},
		Catalog:   func(context.Context) (unmapped.Catalog, error) { return f.catalog, nil },
		Downloads: func(context.Context) ([]string, error) { return f.downloads, nil },
		Importer:  f.adopter,
		Pub:       f.bus,
		Log:       slog.New(slog.NewTextHandler(f.log, nil)),
		Job: func() (domain.JobState, bool) {
			if f.job == nil {
				return domain.JobState{}, false
			}
			return *f.job, true
		},
		Now: func() time.Time { return f.now },
	})
	return f
}

// file writes a file under a root folder and returns its path.
func (f *fixture) file(root, rel string) string {
	f.t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("data"), 0o644); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *fixture) scan() {
	f.t.Helper()
	if err := f.svc.Scan(f.t.Context()); err != nil {
		f.t.Fatal(err)
	}
}

// entries lists every stored entry, ignored ones included.
func (f *fixture) entries() []domain.UnmappedEntry {
	f.t.Helper()
	var out []domain.UnmappedEntry
	for _, root := range []string{f.movies, f.tv, f.books} {
		list, err := f.svc.d.Entries.ByRoot(f.t.Context(), root)
		if err != nil {
			f.t.Fatal(err)
		}
		out = append(out, list...)
	}
	return out
}

func (f *fixture) entry(path string) domain.UnmappedEntry {
	f.t.Helper()
	e, ok, err := f.svc.d.Entries.ByPath(f.t.Context(), path)
	if err != nil || !ok {
		f.t.Fatalf("no entry for %s: %v", path, err)
	}
	return e
}

func (f *fixture) logged(msg string) int { return strings.Count(f.log.String(), "msg=\""+msg+"\"") }
