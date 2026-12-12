// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

// logTo sends the importer's log into a buffer.
func (e *env) logTo() *bytes.Buffer {
	var buf bytes.Buffer
	e.svc.d.Log = slog.New(slog.NewTextHandler(&buf, nil))
	return &buf
}

// rooted makes the library folder, and any extra ones, root folders.
func (e *env) rooted(extra ...string) {
	roots := append([]string{e.lib}, extra...)
	e.svc.d.Roots = func() []string { return roots }
}

func movieRef() domain.ItemRef { return domain.ItemRef{Kind: domain.KindMovie, ID: 1} }

func TestAdoptLinksAMovieFileInPlace(t *testing.T) {
	e := newEnv(t)
	e.rooted()
	logs := e.logTo()
	path := write(t, filepath.Join(e.lib, "Example Movie (2021)", "Example.Movie.2021.1080p.WEB-DL.x264-GRP.mkv"), "movie")
	r := e.svc.Adopt(ctx, AdoptRequest{Path: path, Items: []domain.ItemRef{movieRef()}, Actor: "user"})
	if r.Outcome != AdoptAdopted || len(r.Items) != 1 || r.Items[0].Ref != movieRef() {
		t.Fatalf("result %+v", r)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the file moved: %v", err)
	}
	f, ok, _ := e.st.Library().File(ctx, e.mv.m.FileID)
	if !ok || f.Path != path || f.Size != 5 || f.Quality != "webdl-1080p" || f.Group != "GRP" || f.Revision != 1 || f.Item != movieRef() {
		t.Fatalf("library file %+v (linked %v)", f, ok)
	}
	evs := e.rec.Of(domain.EvImportCompleted)
	if len(evs) != 1 || evs[0].Actor != "user" {
		t.Fatalf("events %+v", evs)
	}
	o := evs[0].Data.(domain.ImportEventData).Outcome
	if o.DownloadID != 0 || o.Status != domain.ImportImported || o.Items[0].Outcome != "imported" ||
		o.Items[0].Placement != domain.PlacementInPlace || o.Items[0].NewPaths[0] != path || o.Items[0].Quality != "WEBDL-1080p" {
		t.Fatalf("outcome %+v", o)
	}
	if strings.Count(logs.String(), "file adopted") != 1 {
		t.Errorf("log: %s", logs)
	}
}

func TestAdoptTakesTheGivenQuality(t *testing.T) {
	e := newEnv(t)
	e.rooted()
	path := write(t, filepath.Join(e.lib, "x", "anything.mkv"), "movie")
	q := &domain.LibraryFile{Quality: "bluray-2160p", FormatScore: 40, Group: "OLD", Revision: 2, Edition: "Director's Cut"}
	if r := e.svc.Adopt(ctx, AdoptRequest{Path: path, Items: []domain.ItemRef{movieRef()}, Quality: q, Actor: "user"}); r.Outcome != AdoptAdopted {
		t.Fatalf("%+v", r)
	}
	f, _, _ := e.st.Library().File(ctx, e.mv.m.FileID)
	if f.Quality != "bluray-2160p" || f.FormatScore != 40 || f.Group != "OLD" || f.Revision != 2 || f.Edition != "Director's Cut" {
		t.Fatalf("%+v", f)
	}
}

func TestAdoptLinksEveryNamedEpisode(t *testing.T) {
	e, svc, eps := tvEnv(t, "")
	root := filepath.Join(filepath.Dir(e.lib), "tv")
	e.rooted(root)
	path := write(t, filepath.Join(root, "Example Show", "Season 01", "Example Show - S01E01E02.mkv"), "eps")
	r := e.svc.Adopt(ctx, AdoptRequest{Path: path, Items: []domain.ItemRef{eps[0].Ref(), eps[1].Ref()}, Actor: "user"})
	if r.Outcome != AdoptAdopted || len(r.Items) != 2 {
		t.Fatalf("%+v", r)
	}
	after, _ := svc.Episodes(ctx, eps[0].SeriesID)
	if after[0].FileID == 0 || after[0].FileID != after[1].FileID || after[2].FileID != 0 {
		t.Fatalf("episodes %+v", after)
	}
	o := e.rec.Of(domain.EvImportCompleted)[0].Data.(domain.ImportEventData).Outcome
	if len(o.Items) != 2 || o.Items[1].Placement != domain.PlacementInPlace {
		t.Fatalf("%+v", o)
	}
}

func TestAdoptLinksATrack(t *testing.T) {
	e, svc, al := musicEnv(t, "")
	root := filepath.Join(filepath.Dir(e.lib), "music")
	e.rooted(root)
	tracks, _ := svc.Tracks(ctx, al.ID)
	path := write(t, filepath.Join(root, "Example Artist", "First Album (2020)", "01 - Opening.flac"), "flac")
	if r := e.svc.Adopt(ctx, AdoptRequest{Path: path, Items: []domain.ItemRef{tracks[0].Ref()}, Actor: "user"}); r.Outcome != AdoptAdopted {
		t.Fatalf("%+v", r)
	}
	after, _ := svc.Tracks(ctx, al.ID)
	f, ok, _ := e.st.Library().File(ctx, after[0].FileID)
	if !ok || f.Path != path || f.Quality != "flac" || after[1].FileID != 0 {
		t.Fatalf("%+v %v", f, ok)
	}
}

func TestAdoptOntoAnItemWithAFile(t *testing.T) {
	e := newEnv(t)
	e.rooted()
	old := write(t, filepath.Join(e.lib, "Example Movie (2021)", "old.mkv"), "old")
	f, _ := e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: movieRef(), Path: old, Quality: "hdtv-720p", Revision: 1})
	e.mv.m.FileID = f.ID
	path := write(t, filepath.Join(e.lib, "Example Movie (2021)", "Example.Movie.2021.1080p.BluRay.mkv"), "new")
	r := e.svc.Adopt(ctx, AdoptRequest{Path: path, Items: []domain.ItemRef{movieRef()}, Actor: "user"})
	if r.Outcome != AdoptOccupied || len(r.Current) != 1 || r.Current[0] != old || e.mv.m.FileID != f.ID || !exists(old) {
		t.Fatalf("occupied: %+v", r)
	}
	if len(e.rec.Of(domain.EvImportCompleted)) != 0 {
		t.Fatal("published while occupied")
	}
	r = e.svc.Adopt(ctx, AdoptRequest{Path: path, Items: []domain.ItemRef{movieRef()}, Replace: true, Actor: "user"})
	if r.Outcome != AdoptAdopted || len(r.Replaced) != 1 || r.Replaced[0] != old || exists(old) {
		t.Fatalf("replace: %+v", r)
	}
	acts, _, _ := e.runner.Actions(ctx, 0, 10)
	if len(acts) != 1 || acts[0].RuleID != RuleUpgradeReplace || acts[0].Evidence["cause"] != "adopt" || len(r.ReplacedActions) != 1 ||
		r.ReplacedActions[0] != acts[0].ID {
		t.Fatalf("recycle action %+v", acts)
	}
	cur, _, _ := e.st.Library().File(ctx, e.mv.m.FileID)
	if cur.Path != path {
		t.Fatalf("current %+v", cur)
	}
	o := e.rec.Of(domain.EvImportCompleted)[0].Data.(domain.ImportEventData).Outcome
	if o.Items[0].ReplacedPaths[0] != old {
		t.Fatalf("%+v", o)
	}
}

func TestAdoptRefusals(t *testing.T) {
	e := newEnv(t)
	outside := t.TempDir()
	e.rooted()
	path := write(t, filepath.Join(e.lib, "a.mkv"), "x")
	tracked := write(t, filepath.Join(e.lib, "b.mkv"), "x")
	_, _ = e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: domain.ItemRef{Kind: domain.KindMovie, ID: 5}, Path: tracked})
	elsewhere := write(t, filepath.Join(outside, "c.mkv"), "x")
	mode := domain.ModeActive
	e.svc.d.Modes = func(domain.MediaKind) domain.KindMode { return mode }
	req := func(p string) AdoptRequest {
		return AdoptRequest{Path: p, Items: []domain.ItemRef{movieRef()}, Actor: "user"}
	}
	cases := map[string]struct {
		r    AdoptRequest
		want string
	}{
		"gone":       {req(filepath.Join(e.lib, "nope.mkv")), AdoptStateChanged},
		"tracked":    {req(tracked), AdoptStateChanged},
		"outside":    {req(elsewhere), AdoptStateChanged},
		"no items":   {AdoptRequest{Path: path}, AdoptStateChanged},
		"mixed":      {AdoptRequest{Path: path, Items: []domain.ItemRef{movieRef(), {Kind: domain.KindTV, ID: 1}}}, AdoptStateChanged},
		"no such":    {AdoptRequest{Path: path, Items: []domain.ItemRef{{Kind: domain.KindMovie, ID: 77}}}, AdoptStateChanged},
		"other kind": {AdoptRequest{Path: path, Items: []domain.ItemRef{{Kind: domain.KindBook, ID: 1}}}, AdoptStateChanged},
	}
	for name, c := range cases {
		if r := e.svc.Adopt(ctx, c.r); r.Outcome != c.want {
			t.Errorf("%s: %+v", name, r)
		}
	}
	mode = domain.ModeShadow
	if r := e.svc.Adopt(ctx, req(path)); r.Outcome != AdoptWould {
		t.Errorf("shadow: %+v", r)
	}
	mode = domain.ModeDisabled
	if r := e.svc.Adopt(ctx, req(path)); r.Outcome != AdoptKindInactive {
		t.Errorf("disabled: %+v", r)
	}
	if e.mv.m.FileID != 0 || len(e.rec.Of(domain.EvImportCompleted)) != 0 {
		t.Fatal("a refused adoption changed something")
	}
}

func TestAdoptRefusalsSayWhy(t *testing.T) {
	e := newEnv(t)
	e.rooted()
	path := write(t, filepath.Join(e.lib, "a.mkv"), "x")
	for name, items := range map[string][]domain.ItemRef{"no items": nil, "mixed": {movieRef(), {Kind: domain.KindTV, ID: 1}}} {
		if r := e.svc.Adopt(ctx, AdoptRequest{Path: path, Items: items}); r.Message != "the items must be of one media kind" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	e.mv.setErr = errors.New("disk full")
	if r := e.svc.Adopt(ctx, AdoptRequest{Path: path, Items: []domain.ItemRef{movieRef()}}); r.Outcome != AdoptFailed || r.Message != "disk full" {
		t.Errorf("link fails: %+v", r)
	}
}

func TestAdoptNeedsALinkerOfTheKind(t *testing.T) {
	book := []domain.ItemRef{{Kind: domain.KindBook, ID: 1}}
	tvE, _, _ := tvEnv(t, "")
	musicE, _, _ := musicEnv(t, "")
	for name, e := range map[string]*env{"tv": tvE, "music": musicE} {
		e.rooted()
		path := write(t, filepath.Join(e.lib, "a.epub"), "x")
		if r := e.svc.Adopt(ctx, AdoptRequest{Path: path, Items: book}); r.Message != "files of this kind cannot be linked yet" {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestAdoptOntoEpisodesSharingAFile(t *testing.T) {
	e, svc, eps := tvEnv(t, "")
	root := filepath.Join(filepath.Dir(e.lib), "tv")
	e.rooted(root)
	old := write(t, filepath.Join(root, "Example Show", "Season 01", "old.mkv"), "old")
	f, _ := e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: eps[0].Ref(), Path: old, Quality: "hdtv-720p", Revision: 1})
	_ = svc.SetEpisodeFile(ctx, []int64{eps[0].ID, eps[1].ID}, f.ID)
	path := write(t, filepath.Join(root, "Example Show", "Season 01", "Example Show - S01E01E02.mkv"), "new")
	req := AdoptRequest{Path: path, Items: []domain.ItemRef{eps[0].Ref(), eps[1].Ref()}, Actor: "user"}
	if r := e.svc.Adopt(ctx, req); r.Outcome != AdoptOccupied || len(r.Current) != 1 {
		t.Fatalf("occupied: %+v", r)
	}
	req.Replace = true
	if r := e.svc.Adopt(ctx, req); r.Outcome != AdoptAdopted || len(r.Replaced) != 1 || r.Replaced[0] != old || exists(old) {
		t.Fatalf("replace: %+v", r)
	}
}

func TestAdoptAWholeAlbumFile(t *testing.T) {
	e, svc, al := musicEnv(t, "")
	root := filepath.Join(filepath.Dir(e.lib), "music")
	e.rooted(root)
	tracks, _ := svc.Tracks(ctx, al.ID)
	var refs []domain.ItemRef
	for _, tr := range tracks {
		refs = append(refs, tr.Ref())
	}
	path := write(t, filepath.Join(root, "Example Artist", "First Album (2020)", "First Album.flac"), "flac")
	if r := e.svc.Adopt(ctx, AdoptRequest{Path: path, Items: refs, Actor: "user"}); r.Outcome != AdoptAdopted {
		t.Fatalf("%+v", r)
	}
	after, _ := svc.Tracks(ctx, al.ID)
	for _, tr := range after {
		if tr.FileID == 0 || tr.FileID != after[0].FileID {
			t.Fatalf("tracks %+v", after)
		}
	}
	if f, _, _ := e.st.Library().File(ctx, after[0].FileID); f.Revision != 1 || f.Quality != "flac" {
		t.Fatalf("%+v", f)
	}
}
