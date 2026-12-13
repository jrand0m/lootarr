// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestKindOfCategory(t *testing.T) {
	if got := kindOfCategory(nil, DefaultCategories[domain.KindTV]); got != domain.KindTV {
		t.Errorf("default tv category: %q", got)
	}
	if got := kindOfCategory(&fakeDL{category: "films"}, "films"); got != domain.KindMovie {
		t.Errorf("the client's own category names the first kind filed there: %q", got)
	}
	for _, cat := range []string{"", "other"} {
		if got := kindOfCategory(&fakeDL{}, cat); got != "" {
			t.Errorf("%q names no kind: %q", cat, got)
		}
	}
}

func TestUntrackedAttention(t *testing.T) {
	cases := []struct {
		category string
		kind     domain.MediaKind
		want     string
	}{
		{"movies", domain.KindMovie, "Added outside lootarr: it sits in “movies”, but lootarr has no record of it, so nothing imports it"},
		{"isos", "", "Added outside lootarr in the “isos” category; lootarr does not track it"},
		{"", "", "Added outside lootarr; lootarr does not track it"},
	}
	for _, c := range cases {
		a := untrackedAttention(c.category, c.kind)
		if a != (Attention{Reason: ReasonUntracked, Message: c.want, Assignable: true}) {
			t.Errorf("%q: %+v", c.category, a)
		}
	}
}

// stray puts a torrent lootarr never sent into the fake client.
func stray(e *env, id, name, category string, state domain.DownloadState) {
	e.dl.set(id, func(s *plugin.Snapshot) {
		s.DownloadID, s.Name, s.Category, s.State, s.Size, s.Progress, s.SavePath = id, name, category, state, 42, 1, "/data/"+category
	})
}

func TestUntrackedListsOnlyWhatLootarrDoesNotTrack(t *testing.T) {
	e, _, _ := assignEnv(t)
	mine := e.grab(t, "aaaa")
	stray(e, "MOV", "Example.2021.1080p.WEB-DL-GRP", "movies", domain.StateCompleted)
	stray(e, "SHOW", "Show.Name.S02.1080p.WEB-GRP", "movies", domain.StateDownloading)
	stray(e, "ISO", "debian.iso", "isos", domain.StateCompleted)
	broken := newDL()
	broken.listErr = errors.New("connection refused")
	e.svc.d.Plugins = &plugins{ix: e.ix, dls: []Downloader{{Key: "qb", Impl: e.dl}, {Key: "box", Impl: broken}}}

	got, err := e.svc.Untracked(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Untracked{}
	for _, u := range got.Items {
		byID[u.ID] = u
	}
	if len(got.Items) != 3 || !reflect.DeepEqual(got.Unreachable, []domain.ObjectKey{"box"}) {
		t.Fatalf("%+v", got)
	}
	if _, tracked := byID[mine.DownloadID]; tracked {
		t.Fatal("lootarr's own download is not untracked")
	}
	m := byID["MOV"]
	if m.Client != "qb" || m.Name != "Example.2021.1080p.WEB-DL-GRP" || m.Category != "movies" || m.State != "completed" ||
		m.Size != 42 || m.Progress != 1 || m.Kind != domain.KindMovie || m.Attention.Reason != ReasonUntracked || !m.Attention.Assignable {
		t.Fatalf("%+v", m)
	}
	if byID["SHOW"].Kind != domain.KindTV || byID["ISO"].Kind != domain.KindMovie ||
		!strings.Contains(byID["ISO"].Attention.Message, "“isos” category") {
		t.Fatalf("%+v", got.Items)
	}
	e.svc.d.Plugins = &plugins{ix: e.ix}
	if got, err := e.svc.Untracked(ctx); err != nil || got.Items == nil || len(got.Items) != 0 {
		t.Fatalf("no clients: %+v %v", got, err)
	}
}

func TestAdoptOptions(t *testing.T) {
	e, _, sh := assignEnv(t)
	stray(e, "MOV", "Example.2021.1080p.WEB-DL-GRP", "radarr", domain.StateCompleted)
	o, err := e.svc.AdoptOptions(ctx, "qb", "mov", "", "")
	if err != nil || o.Download != 0 || o.Title != "Example.2021.1080p.WEB-DL-GRP" || o.Downloader != "qb" || o.Category != "radarr" ||
		o.Kind != domain.KindMovie || len(o.Kinds) != 4 || o.Parsed.Title != "Example" || len(o.Candidates) != 1 ||
		o.Attention == nil || o.Attention.Reason != ReasonUntracked {
		t.Fatalf("%+v %v", o, err)
	}
	sh.found = []Candidate{exactMovie(mov2, "Found")}
	if o, err := e.svc.AdoptOptions(ctx, "qb", "MOV", domain.KindTV, "fo"); err != nil || o.Kind != domain.KindTV || o.Candidates[0].Item != mov2 {
		t.Fatalf("%+v %v", o, err)
	}
	mine := e.grab(t, "aaaa")
	for name, c := range map[string]struct {
		client domain.ObjectKey
		id     string
		want   error
	}{
		"tracked":    {"qb", mine.DownloadID, ErrTracked},
		"not listed": {"qb", "NOPE", ErrNotInClient},
		"no client":  {"zz", "MOV", ErrUnknownClient},
	} {
		if _, err := e.svc.AdoptOptions(ctx, c.client, c.id, "", ""); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	e.dl.listErr = errors.New("connection refused")
	if _, err := e.svc.AdoptOptions(ctx, "qb", "MOV", "", ""); err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatal(err)
	}
	e.dl.listErr = nil
	sh.err = errors.New("library unreadable")
	if _, err := e.svc.AdoptOptions(ctx, "qb", "MOV", "", ""); err == nil {
		t.Fatal("shelf error")
	}
}

func TestAdoptMovesTheTorrentAndTracksItLikeTheMigration(t *testing.T) {
	e, c, _ := assignEnv(t)
	stray(e, "MOV", "Example.2021.1080p.WEB-DL-GRP", "radarr", domain.StateCompleted)

	dry, err := e.svc.Adopt(ctx, "qb", "mov", AdoptRequest{Kind: domain.KindMovie, DryRun: true})
	if err != nil || dry.Status != Planned || dry.Category != "movies" || !reflect.DeepEqual(dry.Links, []domain.ItemRef{mov1}) ||
		dry.Message != "Would file under “movies” and link to 1 item" || len(c.ops) != 0 {
		t.Fatalf("dry %+v %v %v", dry, err, c.ops)
	}
	if list, _ := e.st.Queue().Downloads(ctx, domain.StateQueued); len(list) != 0 {
		t.Fatal("a dry run records nothing")
	}

	r, err := e.svc.Adopt(ctx, "qb", "mov", AdoptRequest{Kind: domain.KindMovie})
	if err != nil || r.Status != Assigned || r.ID == 0 || r.Category != "movies" || !reflect.DeepEqual(r.Links, []domain.ItemRef{mov1}) ||
		r.Message != "Filed under “movies” and linked to 1 item; lootarr tracks it now and imports it once it is complete" {
		t.Fatalf("%+v %v", r, err)
	}
	if strings.Join(c.ops, ",") != "category:movies" || e.dl.ensured != 1 {
		t.Fatalf("only a category write reaches the client: %v", c.ops)
	}
	d, err := e.svc.Get(ctx, r.ID)
	if err != nil || d.Downloader != "qb" || d.DownloadID != "MOV" || d.Kind != domain.KindMovie || d.Category != "movies" ||
		d.Title != "Example.2021.1080p.WEB-DL-GRP" || d.Size != 42 || d.State != domain.StateQueued ||
		len(d.Links) != 1 || d.Links[0].Item != mov1 || d.Links[0].Status != domain.LinkPending {
		t.Fatalf("%+v %v", d.Download, err)
	}
	g, ok, err := e.st.Queue().Grab(ctx, d.GrabID)
	if err != nil || !ok || g.Origin != OriginAdopted || g.Release.InfoHash != "MOV" || !g.Decision.Accepted || !reflect.DeepEqual(g.ItemRefs, []domain.ItemRef{mov1}) {
		t.Fatalf("grab %+v %v", g, err)
	}
	ev := e.rec.Of(domain.EvDownloadAssigned)
	if len(ev) != 1 || !reflect.DeepEqual(ev[0].Data, domain.DownloadAssignedData{DownloadID: r.ID, Title: d.Title, Downloader: "qb",
		ToKind: domain.KindMovie, FromCategory: "radarr", ToCategory: "movies", Links: []domain.ItemRef{mov1}}) {
		t.Fatalf("%+v", ev)
	}
	if e.jobs.runs == 0 {
		t.Fatal("the poll is woken")
	}
	if _, err := e.svc.Adopt(ctx, "qb", "MOV", AdoptRequest{Kind: domain.KindMovie}); !errors.Is(err, ErrTracked) {
		t.Fatalf("adopted once: %v", err)
	}
	if err := e.svc.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if after, _ := e.svc.Get(ctx, r.ID); after.State == domain.StateQueued {
		t.Fatalf("the poll follows the adopted download: %s", after.State)
	}
}

func TestAdoptInItsOwnCategoryWithPickedItems(t *testing.T) {
	e, c, sh := assignEnv(t)
	stray(e, "SHOW", "Show.Name.S02.1080p.WEB-GRP", "tv", domain.StateDownloading)
	sh.exact = nil
	r, err := e.svc.Adopt(ctx, "qb", "SHOW", AdoptRequest{Kind: domain.KindTV, Items: []domain.ItemRef{ep11, ep12}})
	if err != nil || r.Status != Assigned || len(r.Links) != 2 || len(c.ops) != 0 || len(sh.checked) != 1 {
		t.Fatalf("explicit items need no name match and no category move: %+v %v %v", r, err, c.ops)
	}
}

func TestAdoptWithoutAUniqueMatchIsRefused(t *testing.T) {
	e, c, sh := assignEnv(t)
	stray(e, "MOV", "Example.2021.1080p.WEB-DL-GRP", "movies", domain.StateCompleted)
	sh.exact = append(sh.exact, exactMovie(mov2, "Example"))
	r, err := e.svc.Adopt(ctx, "qb", "MOV", AdoptRequest{Kind: domain.KindMovie})
	if !errors.Is(err, ErrNoMatch) || r.Status != NeedsConfirmation || len(r.Candidates) != 2 || r.Message != "2 library items match the release name; pick one" {
		t.Fatalf("%+v %v", r, err)
	}
	sh.exact = nil
	r, err = e.svc.Adopt(ctx, "qb", "MOV", AdoptRequest{Kind: domain.KindMovie, DryRun: true})
	if !errors.Is(err, ErrNoMatch) || r.Message != "No library item matches the name; pick one" || r.Links == nil {
		t.Fatalf("%+v %v", r, err)
	}
	if len(c.ops) != 0 || len(e.rec.Of(domain.EvDownloadAssigned)) != 0 {
		t.Fatal("nothing changes")
	}
	if list, _ := e.st.Queue().Downloads(ctx, domain.StateQueued); len(list) != 0 {
		t.Fatal("nothing is tracked")
	}
}

func TestAdoptFailuresChangeNothing(t *testing.T) {
	e, c, sh := assignEnv(t)
	stray(e, "MOV", "Example.2021.1080p.WEB-DL-GRP", "radarr", domain.StateCompleted)
	fails := func(name string, client domain.ObjectKey, req AdoptRequest, has string) {
		t.Helper()
		if _, err := e.svc.Adopt(ctx, client, "MOV", req); err == nil || !strings.Contains(err.Error(), has) {
			t.Errorf("%s: %v", name, err)
		}
		if list, _ := e.st.Queue().Downloads(ctx, domain.StateQueued); len(list) != 0 {
			t.Errorf("%s tracked it", name)
		}
	}
	fails("kind", "qb", AdoptRequest{Kind: "film"}, "unknown media kind")
	fails("books", "qb", AdoptRequest{Kind: domain.KindBook}, "Books cannot be imported yet")
	fails("client", "zz", AdoptRequest{Kind: domain.KindMovie}, "no downloader with this key")
	sh.checkErr = errors.New("no such movie")
	fails("bad item", "qb", AdoptRequest{Kind: domain.KindMovie, Items: []domain.ItemRef{mov2}}, "no such movie")
	sh.checkErr, sh.err = nil, errors.New("library unreadable")
	fails("shelf", "qb", AdoptRequest{Kind: domain.KindMovie}, "library unreadable")
	sh.err = nil
	c.opErr = errors.New("client says no")
	fails("category write", "qb", AdoptRequest{Kind: domain.KindMovie}, "client says no")
	c.opErr = nil
	e.svc.d.Modes = func(domain.MediaKind) domain.KindMode { return domain.ModeShadow }
	fails("shadow dry run", "qb", AdoptRequest{Kind: domain.KindMovie, DryRun: true}, "shadow mode")
	fails("shadow", "qb", AdoptRequest{Kind: domain.KindMovie}, "shadow mode")
	if len(e.rec.Of(domain.EvClientShadowed)) != 1 {
		t.Fatal("the shadow write is recorded")
	}
	e.svc.d.Modes = nil
	e.svc.d.Plugins = &plugins{ix: e.ix, dls: []Downloader{{Key: "qb", Impl: e.dl}}} // no category writes
	fails("unsupported", "qb", AdoptRequest{Kind: domain.KindMovie}, "not supported")
	if strings.Join(c.ops, ",") != "category:movies" {
		t.Fatalf("only the refused write reached the client: %v", c.ops)
	}
}

func TestAdoptHTTP(t *testing.T) {
	e, _, srv := controlEnv(t)
	e.svc.d.Shelf = &fakeShelf{exact: []Candidate{exactMovie(mov1, "Example")}}
	stray(e, "MOV", "Example.2021.1080p.WEB-DL-GRP", "radarr", domain.StateCompleted)
	stray(e, "ODD", "Something.Else.2020", "radarr", domain.StateCompleted)
	mine := e.grab(t, "aaaa")
	p := "/api/v1/downloaders/qb/torrents/MOV/adopt"
	run(t, srv, []step{
		{"GET", "/api/v1/queue/untracked", "", 200, `"reason":"untracked"`},
		{"GET", p, "", 200, `"kind":"movie"`},
		{"GET", p + "?kind=tv&q=ex", "", 200, `"kind":"tv"`},
		{"GET", p + "?kind=film", "", 400, "unknown media kind"},
		{"GET", "/api/v1/downloaders/qb/torrents/NOPE/adopt", "", 404, "not_found"},
		{"GET", "/api/v1/downloaders/qb/torrents/" + mine.DownloadID + "/adopt", "", 409, `"tracked"`},
		{"POST", p, `{"kind":"film"}`, 400, "invalid"},
		{"POST", p, `{"bogus":1}`, 400, ""},
		{"POST", "/api/v1/downloaders/zz/torrents/MOV/adopt", `{"kind":"movie"}`, 404, "not_found"},
		{"POST", "/api/v1/downloaders/qb/torrents/ODD/adopt", `{"kind":"movie"}`, 200, `"status":"assigned"`},
		{"POST", p, `{"kind":"movie","dryRun":true}`, 200, `"status":"planned"`},
		{"POST", p, `{"kind":"movie"}`, 200, `"status":"assigned"`},
	})
	e.svc.d.Shelf = &fakeShelf{}
	stray(e, "NEW", "Unknown.Film.2019", "radarr", domain.StateCompleted)
	run(t, srv, []step{
		{"POST", "/api/v1/downloaders/qb/torrents/NEW/adopt", `{"kind":"movie"}`, 422, `"code":"no_match"`},
		{"POST", "/api/v1/downloaders/qb/torrents/NEW/adopt", `{"kind":"movie"}`, 422, `"result":{"id":0,"status":"needs-confirmation"`},
		{"POST", "/api/v1/downloaders/qb/torrents/NEW/adopt", `{"kind":"movie","items":[{"kind":"movie","id":1}]}`, 200, `"status":"assigned"`},
	})
}

func TestUntrackedAndAdoptNeedTheStore(t *testing.T) {
	e, _, srv := controlEnv(t)
	stray(e, "MOV", "Example.2021.1080p.WEB-DL-GRP", "radarr", domain.StateCompleted)
	_ = e.st.Close()
	if _, err := e.svc.Untracked(ctx); err == nil {
		t.Fatal("untracked")
	}
	if _, err := e.svc.Adopt(ctx, "qb", "MOV", AdoptRequest{Kind: domain.KindMovie, Items: []domain.ItemRef{mov1}}); err == nil {
		t.Fatal("adopt")
	}
	run(t, srv, []step{{"GET", "/api/v1/queue/untracked", "", 502, "upstream"}})
}
