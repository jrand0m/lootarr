// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

var ut0 = time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)

func entry(root, rel string, conf domain.Confidence) domain.UnmappedEntry {
	e := domain.UnmappedEntry{Root: root, Kind: domain.KindMovie, Path: filepath.Join(root, rel), Size: 100,
		ModifiedAt: ut0, FirstSeen: ut0, LastSeen: ut0}
	if conf != domain.ConfidenceNone {
		e.Suggestions = []domain.Suggestion{{Items: []domain.EventItem{{Ref: domain.ItemRef{Kind: domain.KindMovie, ID: 7}, Title: "Dockside"}},
			Label: "Dockside (2026)", Confidence: conf, Reasons: []string{"title matches"}}}
	}
	return e
}

func paths(list []domain.UnmappedEntry) []string {
	out := []string{}
	for _, e := range list {
		out = append(out, e.Path)
	}
	return out
}

func TestUnmappedSchemaRejectsBadValues(t *testing.T) {
	st := open(t, t.TempDir())
	for _, q := range []string{
		"INSERT INTO unmapped_files (root, kind, path, size, modified_at, first_seen, last_seen) VALUES ('/r', 'game', '/r/a', 1, 0, 0, 0)",
		"INSERT INTO unmapped_files (root, kind, path, size, modified_at, first_seen, last_seen, confidence) VALUES ('/r', 'movie', '/r/b', 1, 0, 0, 0, 'sure')",
		"INSERT INTO unmapped_files (root, kind, path, size, modified_at, first_seen, last_seen, ignored) VALUES ('/r', 'movie', '/r/c', 1, 0, 0, 0, 2)",
	} {
		if err := st.exec(ctx, q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
	must(t, st.exec(ctx, "INSERT INTO unmapped_files (root, kind, path, size, modified_at, first_seen, last_seen) VALUES ('/r', 'book', '/r/d', 1, 0, 0, 0)"))
	if err := st.exec(ctx, "INSERT INTO unmapped_files (root, kind, path, size, modified_at, first_seen, last_seen) VALUES ('/r', 'movie', '/r/d', 1, 0, 0, 0)"); err == nil {
		t.Error("a path is listed twice")
	}
	var n int
	must(t, st.R().QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name IN ('unmapped_files_root', 'unmapped_files_list')").Scan(&n))
	if n != 2 {
		t.Errorf("indexes: %d", n)
	}
}

func TestUnmappedUpsertKeepsFirstSeenAndIgnored(t *testing.T) {
	st := open(t, t.TempDir())
	u := st.Unmapped()
	e, err := u.Upsert(ctx, entry("/m", "Dockside (2026)/d.mkv", domain.ConfidenceHigh))
	must(t, err)
	if e.ID == 0 {
		t.Fatal("no id")
	}
	must(t, u.SetIgnored(ctx, e.ID, true))
	later := ut0.Add(48 * time.Hour)
	upd := entry("/m", "Dockside (2026)/d.mkv", domain.ConfidenceLow)
	upd.Size, upd.ModifiedAt, upd.FirstSeen, upd.LastSeen = 200, later, later, later
	again, err := u.Upsert(ctx, upd)
	must(t, err)
	if again.ID != e.ID {
		t.Errorf("id changed: %d → %d", e.ID, again.ID)
	}
	got, ok, err := u.Get(ctx, e.ID)
	must(t, err)
	if !ok || got.Size != 200 || !got.ModifiedAt.Equal(later) || !got.LastSeen.Equal(later) || !got.FirstSeen.Equal(ut0) ||
		!got.Ignored || got.Confidence() != domain.ConfidenceLow || got.Folder != "Dockside (2026)" || got.Suggestions[0].Label != "Dockside (2026)" {
		t.Errorf("after update: %+v", got)
	}
	if _, ok, _ := u.Get(ctx, 999); ok {
		t.Error("unknown id found")
	}
	must(t, u.SetIgnored(ctx, e.ID, false))
	if got, _, _ := u.Get(ctx, e.ID); got.Ignored {
		t.Error("still ignored")
	}
	byPath, ok, err := u.ByPath(ctx, upd.Path)
	must(t, err)
	if !ok || byPath.ID != e.ID {
		t.Errorf("by path: %+v %v", byPath, ok)
	}
}

func TestUnmappedByRootAndDelete(t *testing.T) {
	st := open(t, t.TempDir())
	u := st.Unmapped()
	a, _ := u.Upsert(ctx, entry("/m", "a.mkv", domain.ConfidenceNone))
	_, _ = u.Upsert(ctx, entry("/m", "b.mkv", domain.ConfidenceNone))
	_, _ = u.Upsert(ctx, entry("/m2", "c.mkv", domain.ConfidenceNone))
	list, err := u.ByRoot(ctx, "/m")
	must(t, err)
	if got := paths(list); !slices.Equal(got, []string{"/m/a.mkv", "/m/b.mkv"}) {
		t.Errorf("by root: %v", got)
	}
	must(t, u.Delete(ctx, a.ID))
	must(t, u.Delete(ctx, a.ID))
	list, _ = u.ByRoot(ctx, "/m")
	if got := paths(list); !slices.Equal(got, []string{"/m/b.mkv"}) {
		t.Errorf("after delete: %v", got)
	}
	must(t, u.DeletePath(ctx, "/m/b.mkv"))
	if list, _ = u.ByRoot(ctx, "/m"); len(list) != 0 {
		t.Errorf("after delete by path: %v", paths(list))
	}
}

func TestUnmappedPageFiltersAndOrder(t *testing.T) {
	st := open(t, t.TempDir())
	u := st.Unmapped()
	for _, e := range []domain.UnmappedEntry{
		entry("/tv", "Show/Season 01/b.mkv", domain.ConfidenceMedium),
		entry("/m", "Zeta (2020)/z.mkv", domain.ConfidenceHigh),
		entry("/m", "Alpha (2021)/a.mkv", domain.ConfidenceLow),
		entry("/m", "top.mkv", domain.ConfidenceNone),
		entry("/m", "Alpha (2021)/extra/x.mkv", domain.ConfidenceHigh),
	} {
		if e.Root == "/tv" {
			e.Kind = domain.KindTV
		}
		_, err := u.Upsert(ctx, e)
		must(t, err)
	}
	hidden, _ := u.Upsert(ctx, entry("/m", "Hidden/h.mkv", domain.ConfidenceHigh))
	must(t, u.SetIgnored(ctx, hidden.ID, true))
	page := func(q UnmappedQuery) []string {
		t.Helper()
		if q.Limit == 0 {
			q.Limit = 50
		}
		list, _, err := u.Page(ctx, q)
		must(t, err)
		return paths(list)
	}
	all := page(UnmappedQuery{})
	want := []string{"/m/Alpha (2021)/a.mkv", "/m/Alpha (2021)/extra/x.mkv", "/m/Zeta (2020)/z.mkv", "/m/top.mkv", "/tv/Show/Season 01/b.mkv"}
	if !slices.Equal(all, want) {
		t.Errorf("default page:\n got %v\nwant %v", all, want)
	}
	cases := map[string]struct {
		q    UnmappedQuery
		want []string
	}{
		"root":       {UnmappedQuery{Root: "/tv"}, []string{"/tv/Show/Season 01/b.mkv"}},
		"kind":       {UnmappedQuery{Kind: domain.KindMovie}, want[:4]},
		"high":       {UnmappedQuery{Confidence: "high"}, []string{"/m/Alpha (2021)/extra/x.mkv", "/m/Zeta (2020)/z.mkv"}},
		"none":       {UnmappedQuery{Confidence: "none"}, []string{"/m/top.mkv"}},
		"ignored":    {UnmappedQuery{Ignored: true}, []string{"/m/Hidden/h.mkv"}},
		"folder":     {UnmappedQuery{Root: "/m", Folder: "Alpha (2021)", HasFolder: true}, []string{"/m/Alpha (2021)/a.mkv"}},
		"top folder": {UnmappedQuery{Root: "/m", HasFolder: true}, []string{"/m/top.mkv"}},
		"q":          {UnmappedQuery{Q: "zeta"}, []string{"/m/Zeta (2020)/z.mkv"}},
		"q by title": {UnmappedQuery{Q: "docksi", Confidence: "low"}, []string{"/m/Alpha (2021)/a.mkv"}},
	}
	for name, c := range cases {
		if got := page(c.q); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %v\nwant %v", name, got, c.want)
		}
	}
	first, next, err := u.Page(ctx, UnmappedQuery{Limit: 2})
	must(t, err)
	if len(first) != 2 || next != first[1].ID {
		t.Fatalf("first page: %v next %d", paths(first), next)
	}
	rest, next2, err := u.Page(ctx, UnmappedQuery{Limit: 2, Cursor: next})
	must(t, err)
	if got := paths(rest); !slices.Equal(got, want[2:4]) || next2 == 0 {
		t.Errorf("second page: %v (next %d)", got, next2)
	}
	last, next3, _ := u.Page(ctx, UnmappedQuery{Limit: 2, Cursor: next2})
	if got := paths(last); !slices.Equal(got, want[4:]) || next3 != 0 {
		t.Errorf("last page: %v (next %d)", got, next3)
	}
	if one, next1, _ := u.Page(ctx, UnmappedQuery{Limit: 1}); len(one) != 1 || next1 != one[0].ID {
		t.Errorf("a page of one: %v (next %d)", paths(one), next1)
	}
	if none, next0, err := u.Page(ctx, UnmappedQuery{}); err != nil || len(none) != 0 || next0 != 0 {
		t.Errorf("a page of none: %v (next %d) %v", paths(none), next0, err)
	}
}

func TestUnmappedSummary(t *testing.T) {
	st := open(t, t.TempDir())
	u := st.Unmapped()
	_, _ = u.Upsert(ctx, entry("/m", "a.mkv", domain.ConfidenceHigh))
	_, _ = u.Upsert(ctx, entry("/m", "b.mkv", domain.ConfidenceHigh))
	_, _ = u.Upsert(ctx, entry("/m", "c.mkv", domain.ConfidenceNone))
	tv := entry("/tv", "d.mkv", domain.ConfidenceMedium)
	tv.Kind = domain.KindTV
	_, _ = u.Upsert(ctx, tv)
	ign, _ := u.Upsert(ctx, entry("/m", "e.mkv", domain.ConfidenceLow))
	must(t, u.SetIgnored(ctx, ign.ID, true))
	s, err := u.Summary(ctx)
	must(t, err)
	if s.Count != 4 || s.Ignored != 1 || s.ByConfidence["high"] != 2 || s.ByConfidence["medium"] != 1 || s.ByConfidence["low"] != 0 ||
		s.ByConfidence["none"] != 1 || s.Roots["/m"] != 3 || s.Roots["/tv"] != 1 {
		t.Errorf("summary: %+v", s)
	}
}

func TestLibraryEachPathStreamsTrackedPaths(t *testing.T) {
	f := newLibraryFixture(t)
	var got []string
	must(t, f.st.Library().EachPath(ctx, func(p string) { got = append(got, p) }))
	slices.Sort(got)
	if want := []string{"/m/M/M.mkv", "/m/Other/O.mkv", "/mu/A/G/01.flac", "/tv/Show/S01E01E02.mkv"}; !slices.Equal(got, want) {
		t.Errorf("paths: %v", got)
	}
	lf, ok, err := f.st.Library().FileByPath(ctx, "/m/M/M.mkv")
	must(t, err)
	if !ok || lf.ID != f.mf.ID {
		t.Errorf("by path: %+v %v", lf, ok)
	}
	if _, ok, _ := f.st.Library().FileByPath(ctx, "/m/none.mkv"); ok {
		t.Error("an untracked path is found")
	}
}

func TestUnmappedUpsertAllWritesABatch(t *testing.T) {
	st := open(t, t.TempDir())
	r, ctx := st.Unmapped(), t.Context()
	if got, err := r.UpsertAll(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("empty batch: %v %v", got, err)
	}
	got, err := r.UpsertAll(ctx, []domain.UnmappedEntry{entry("/m", "A/a.mkv", domain.ConfidenceHigh), entry("/m", "b.mkv", domain.ConfidenceNone)})
	if err != nil || len(got) != 2 || got[0].ID == 0 || got[1].ID == got[0].ID || got[0].Folder != "A" || got[1].Suggestions == nil {
		t.Fatalf("%+v %v", got, err)
	}
	if err := r.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.ByRoot(ctx, "/m"); len(list) != 2 {
		t.Errorf("deleting no ids removes nothing: %d", len(list))
	}
	bad := entry("/m", "c.mkv", domain.ConfidenceNone)
	bad.Kind = "game"
	if _, err := r.UpsertAll(ctx, []domain.UnmappedEntry{entry("/m", "d.mkv", domain.ConfidenceNone), bad}); err == nil {
		t.Fatal("a bad row fails the batch")
	}
	if list, _ := r.ByRoot(ctx, "/m"); len(list) != 2 {
		t.Errorf("a failed batch writes nothing: %d", len(list))
	}
}

func TestUnmappedMarksAndSeen(t *testing.T) {
	st := open(t, t.TempDir())
	r, ctx := st.Unmapped(), t.Context()
	stored, err := r.UpsertAll(ctx, []domain.UnmappedEntry{entry("/m", "a.mkv", domain.ConfidenceHigh), entry("/m", "b.mkv", domain.ConfidenceNone),
		entry("/o", "c.mkv", domain.ConfidenceNone)})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SetIgnored(ctx, stored[1].ID, true); err != nil {
		t.Fatal(err)
	}
	marks, err := r.Marks(ctx, "/m")
	if err != nil || len(marks) != 2 {
		t.Fatalf("%+v %v", marks, err)
	}
	slices.SortFunc(marks, func(a, b domain.UnmappedEntry) int { return int(a.ID - b.ID) })
	m := marks[0]
	if m.ID != stored[0].ID || m.Root != "/m" || m.Path != stored[0].Path || m.Size != 100 || !m.ModifiedAt.Equal(ut0) || !m.FirstSeen.Equal(ut0) ||
		!m.LastSeen.Equal(ut0) || m.Suggestions != nil || m.Ignored || !marks[1].Ignored {
		t.Errorf("marks %+v", marks)
	}
	if err := r.Seen(ctx, nil); err != nil {
		t.Fatal(err)
	}
	m.Size, m.ModifiedAt, m.LastSeen = 200, ut0.Add(time.Hour), ut0.Add(2*time.Hour)
	if err := r.Seen(ctx, []domain.UnmappedEntry{m}); err != nil {
		t.Fatal(err)
	}
	got, _, _ := r.Get(ctx, m.ID)
	if got.Size != 200 || !got.ModifiedAt.Equal(ut0.Add(time.Hour)) || !got.LastSeen.Equal(ut0.Add(2*time.Hour)) || !got.FirstSeen.Equal(ut0) ||
		len(got.Suggestions) != 1 || got.Confidence() != domain.ConfidenceHigh {
		t.Errorf("seen keeps the suggestions: %+v", got)
	}
}
