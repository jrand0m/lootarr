// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package overlimits

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rules"
)

var ctx = context.Background()

const gb = 1_000_000_000

func capped(t *testing.T) decide.QualityProfile {
	t.Helper()
	p, es := decide.CompileProfile(decide.ProfileDoc{Key: "sa", Name: "SA", Kinds: []domain.MediaKind{domain.KindTV, domain.KindMovie},
		Groups: []decide.GroupDoc{{Name: "1080p", Qualities: []decide.QualityID{"webdl-1080p", "bluray-1080p"}}}, Cutoff: "webdl-1080p",
		Upgrades: true, Ceilings: &decide.CeilingsDoc{Movie: 10, Episode: 3}}, nil)
	if len(es) > 0 {
		t.Fatal(es)
	}
	return p
}

type fake struct {
	files    map[int64]domain.LibraryFile
	marked   map[int64]bool
	searched []domain.ItemRef
	noItem   bool
	err      error
}

func newFake() *fake {
	movie := func(id int64, q string, size int64) domain.LibraryFile {
		return domain.LibraryFile{ID: id, Item: domain.ItemRef{Kind: domain.KindMovie, ID: id * 10}, Path: "/m/f", Quality: q, Size: size}
	}
	return &fake{marked: map[int64]bool{}, files: map[int64]domain.LibraryFile{
		1: movie(1, "webdl-2160p", 30*gb),
		2: movie(2, "webdl-1080p", 8*gb),
		3: movie(3, "bluray-1080p", 14*gb),
		4: {ID: 4, Item: domain.ItemRef{Kind: domain.KindTV, ID: 40}, Path: "/tv/e", Quality: "webdl-1080p", Size: 5 * gb},
		5: {ID: 5, Item: domain.ItemRef{Kind: domain.KindMusic, ID: 50}, Path: "/mu/t", Quality: "flac", Size: 1 * gb},
		6: {ID: 6, Item: domain.ItemRef{Kind: domain.KindMovie, ID: 60}, Path: "/m/g", Quality: "remux-1080p", Size: 9 * gb, Replace: true},
	}}
}

func (f *fake) deps(t *testing.T) Deps {
	p := capped(t)
	return Deps{
		Files: func(context.Context) ([]domain.LibraryFile, error) {
			out := make([]domain.LibraryFile, 0, len(f.files))
			for id := int64(1); id <= 6; id++ {
				if lf, ok := f.files[id]; ok {
					out = append(out, lf)
				}
			}
			return out, f.err
		},
		File: func(_ context.Context, id int64) (domain.LibraryFile, bool, error) {
			lf, ok := f.files[id]
			return lf, ok, f.err
		},
		Item: func(_ context.Context, ref domain.ItemRef) (Item, bool) {
			return Item{Title: "Title", Profile: p}, !f.noItem
		},
		Mark: func(_ context.Context, id int64, on bool) error {
			f.marked[id] = on
			lf := f.files[id]
			lf.Replace = on
			f.files[id] = lf
			return f.err
		},
		Search: func(_ context.Context, ref domain.ItemRef) { f.searched = append(f.searched, ref) },
	}
}

func TestRuleShape(t *testing.T) {
	r := Rule(newFake().deps(t))
	if r.ID != RuleID || r.Mode != rules.ModeDryRun || r.Cap != 5 || r.Subject != "file" || r.Description == "" {
		t.Fatalf("%+v", r)
	}
}

func TestFindListsFilesOverTheirLimits(t *testing.T) {
	f := newFake()
	got, err := Rule(f.deps(t)).Find(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, c := range got {
		keys = append(keys, c.Key)
	}
	// 4K movie, oversized movie, oversized episode; not the in-limit movie,
	// the music file or the one already chosen
	if !reflect.DeepEqual(keys, []string{"1", "3", "4"}) {
		t.Fatalf("keys %v", keys)
	}
	e := got[0].Evidence
	if e["reason"] != decide.LimitAbove || e["quality"] != "webdl-2160p" || e["size"] != int64(30*gb) || e["title"] != "Title" || e["path"] != "/m/f" {
		t.Fatalf("evidence %v", e)
	}
	if got[1].Evidence["reason"] != decide.LimitSize || got[1].Evidence["limit"] != int64(10*gb) {
		t.Fatalf("size evidence %v", got[1].Evidence)
	}
	if got[2].Evidence["limit"] != int64(3*gb) || !reflect.DeepEqual(got[0].Ops, []string{"choose", "search"}) {
		t.Fatalf("episode evidence %v ops %v", got[2].Evidence, got[0].Ops)
	}
}

func TestFindSkipsItemsWithoutAProfileAndReportsErrors(t *testing.T) {
	f := newFake()
	f.noItem = true
	if got, err := Rule(f.deps(t)).Find(ctx); err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
	f.err = errors.New("db")
	if _, err := Rule(f.deps(t)).Find(ctx); err == nil {
		t.Fatal("store error")
	}
}

func TestRecheck(t *testing.T) {
	f := newFake()
	r := Rule(f.deps(t))
	cases := []struct {
		key  string
		want bool
	}{{"1", true}, {"2", false}, {"6", false}, {"99", false}, {"x", false}}
	for _, c := range cases {
		ok, _ := r.Recheck(ctx, rules.Candidate{Key: c.key})
		if ok != c.want {
			t.Errorf("%s: %v", c.key, ok)
		}
	}
	f.noItem = true
	if ok, _ := r.Recheck(ctx, rules.Candidate{Key: "1"}); ok {
		t.Fatal("item gone")
	}
	f.err = errors.New("db")
	if _, err := r.Recheck(ctx, rules.Candidate{Key: "1"}); err == nil {
		t.Fatal("store error")
	}
}

func TestActChoosesAndSearchesUndoClears(t *testing.T) {
	f := newFake()
	r := Rule(f.deps(t))
	undo, err := r.Act(ctx, rules.Candidate{Key: "3"})
	if err != nil || undo != "3" {
		t.Fatalf("%q %v", undo, err)
	}
	if !f.marked[3] || !reflect.DeepEqual(f.searched, []domain.ItemRef{{Kind: domain.KindMovie, ID: 30}}) {
		t.Fatalf("marked %v searched %v", f.marked, f.searched)
	}
	if err := r.Undo(ctx, undo); err != nil || f.marked[3] {
		t.Fatalf("undo: %v %v", err, f.marked)
	}
	if undo, err := r.Act(ctx, rules.Candidate{Key: "2"}); err != nil || undo != "" || f.marked[2] || len(f.searched) != 1 {
		t.Fatalf("a file within its limits is left alone: %q %v %v %v", undo, err, f.marked, f.searched)
	}
	if _, err := r.Act(ctx, rules.Candidate{Key: "x"}); err == nil {
		t.Fatal("bad key")
	}
	if err := r.Undo(ctx, "x"); err == nil {
		t.Fatal("bad payload")
	}
	f.err = errors.New("db")
	if _, err := r.Act(ctx, rules.Candidate{Key: "1"}); err == nil || len(f.searched) != 1 {
		t.Fatalf("mark failed: no search (%v, %v)", err, f.searched)
	}
}
