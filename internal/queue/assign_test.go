// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"errors"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

var (
	mov1 = domain.ItemRef{Kind: domain.KindMovie, ID: 1}
	mov2 = domain.ItemRef{Kind: domain.KindMovie, ID: 2}
	ep11 = domain.ItemRef{Kind: domain.KindTV, ID: 11}
	ep12 = domain.ItemRef{Kind: domain.KindTV, ID: 12}
)

func exactMovie(ref domain.ItemRef, title string) Candidate {
	return Candidate{Item: ref, Title: title, Exact: true, Links: []domain.ItemRef{ref}}
}

func TestResolveTargetDecidesTheLinks(t *testing.T) {
	series := Candidate{Item: domain.ItemRef{Kind: domain.KindTV, ID: 7, Variant: "series"}, Title: "Show", Exact: true, Links: []domain.ItemRef{ep11}}
	bare := Candidate{Item: series.Item, Title: "Show", Exact: true, Links: []domain.ItemRef{}}
	loose := Candidate{Item: mov2, Title: "Other", Links: []domain.ItemRef{mov2}}
	cases := []struct {
		name    string
		items   []domain.ItemRef
		cands   []Candidate
		confirm bool
		ok      bool
		links   []domain.ItemRef
		msg     string
		offered int
	}{
		{"one exact", nil, []Candidate{exactMovie(mov1, "A"), loose}, false, true, []domain.ItemRef{mov1}, "", 0},
		{"none", nil, []Candidate{loose}, false, true, []domain.ItemRef{}, "", 0},
		{"several", nil, []Candidate{exactMovie(mov1, "A"), exactMovie(mov2, "B")}, true, false, nil, "2 library items match the release name; pick one", 2},
		{"exact series without episodes", nil, []Candidate{bare}, false, false, nil, "Show matches, but the release name covers none of its episodes; pick them", 1},
		{"picked and named", []domain.ItemRef{ep11}, []Candidate{series}, false, true, []domain.ItemRef{ep11}, "", 0},
		{"picked with the variant", []domain.ItemRef{{Kind: domain.KindTV, ID: 11, Variant: "x"}}, []Candidate{series}, false, true, []domain.ItemRef{{Kind: domain.KindTV, ID: 11, Variant: "x"}}, "", 0},
		{"picked beyond the name", []domain.ItemRef{ep11, ep12}, []Candidate{series, loose}, false, false, nil, "The release name does not name everything you picked; confirm to link it anyway", 1},
		{"picked another kind's id", []domain.ItemRef{{Kind: domain.KindMovie, ID: 11}}, []Candidate{series}, false, false, nil, "The release name does not name everything you picked; confirm to link it anyway", 1},
		{"picked and confirmed", []domain.ItemRef{mov2}, []Candidate{exactMovie(mov1, "A")}, true, true, []domain.ItemRef{mov2}, "", 0},
	}
	for _, c := range cases {
		v := resolveTarget(c.items, c.cands, c.confirm)
		if v.ok != c.ok || !reflect.DeepEqual(v.links, c.links) || v.message != c.msg || len(v.candidates) != c.offered {
			t.Errorf("%s: %+v", c.name, v)
		}
	}
}

func TestGuessKindAndParsedNames(t *testing.T) {
	d := func(title string, kind domain.MediaKind, links ...domain.ItemRef) store.StoredDownload {
		sd := store.StoredDownload{Download: domain.Download{Title: title, Kind: kind}}
		for _, l := range links {
			sd.Links = append(sd.Links, domain.DownloadLink{Item: l})
		}
		return sd
	}
	cases := map[string]struct {
		d    store.StoredDownload
		want domain.MediaKind
	}{
		"linked":     {d("Show.Name.S02.1080p", domain.KindMovie, mov1), domain.KindMovie},
		"episodes":   {d("Show.Name.S02.1080p.WEB-GRP", domain.KindMovie), domain.KindTV},
		"audio":      {d("Artist Name - Album Title (2001) [FLAC]", ""), domain.KindMusic},
		"own kind":   {d("Example.2021.1080p.WEB-DL-GRP", domain.KindBook), domain.KindBook},
		"no clue":    {d("Example.2021.1080p.WEB-DL-GRP", ""), domain.KindMovie},
		"no artist":  {d("[FLAC]", ""), domain.KindMovie},
		"no format":  {d("Artist Name - Album Title (2001)", ""), domain.KindMovie},
		"music kind": {d("Artist Name - Album Title (2001)", domain.KindMusic), domain.KindMusic},
	}
	for name, c := range cases {
		if got := guessKind(c.d); got != c.want {
			t.Errorf("%s: %s", name, got)
		}
	}
	if p := parsedOf("Show.Name.S02E03.1080p", domain.KindTV); p.Title != "Show Name" || !reflect.DeepEqual(p.Seasons, []int{2}) || !reflect.DeepEqual(p.Episodes, []int{3}) {
		t.Errorf("tv %+v", p)
	}
	if p := parsedOf("Example.2021.1080p", domain.KindMovie); p.Title != "Example" || p.Year != 2021 {
		t.Errorf("movie %+v", p)
	}
	if p := parsedOf("Artist Name - Album Title (2001) [FLAC]", domain.KindMusic); p.Artist != "Artist Name" || p.Album != "Album Title" || p.Year != 2001 || p.Title != "" {
		t.Errorf("music %+v", p)
	}
}

func TestSummaries(t *testing.T) {
	cases := []struct {
		links         int
		imported, dry bool
		want          string
	}{
		{0, false, false, "Filed under “tv”; no library item picked, so it stays unlinked"},
		{1, false, false, "Filed under “tv” and linked to 1 item"},
		{3, true, false, "Filed under “tv” and linked to 3 items; import started"},
		{2, false, true, "Would file under “tv” and link to 2 items"},
		{0, false, true, "Would file under “tv”; no library item picked, so it stays unlinked"},
	}
	for _, c := range cases {
		if got := summary("tv", c.links, c.imported, c.dry); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

type fakeShelf struct {
	exact    []Candidate
	found    []Candidate
	err      error
	checkErr error
	queries  []string
	checked  [][]domain.ItemRef
}

func (f *fakeShelf) Candidates(_ context.Context, kind domain.MediaKind, release, query string) ([]Candidate, error) {
	f.queries = append(f.queries, string(kind)+"|"+release+"|"+query)
	if query != "" {
		return f.found, f.err
	}
	return f.exact, f.err
}

func (f *fakeShelf) Check(_ context.Context, _ domain.MediaKind, refs []domain.ItemRef) error {
	f.checked = append(f.checked, refs)
	return f.checkErr
}

// migrated is a finished download as the migration left it: in another
// app's category with no links.
func migrated(t *testing.T, e *env, hash string, state domain.DownloadState) store.StoredDownload {
	t.Helper()
	d := e.grab(t, hash)
	if err := e.st.Queue().Reassign(ctx, d.ID, domain.KindMovie, "radarr", nil); err != nil {
		t.Fatal(err)
	}
	if state != domain.StateQueued {
		if err := e.svc.Transition(ctx, d.ID, state, domain.ActorDownloader, ""); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := e.svc.Get(ctx, d.ID)
	return got
}

func assignEnv(t *testing.T) (*env, *capDL, *fakeShelf) {
	e, c, _ := controlEnv(t)
	sh := &fakeShelf{exact: []Candidate{exactMovie(mov1, "Example")}}
	e.svc.d.Shelf = sh
	return e, c, sh
}

func one(t *testing.T, e *env, req AssignRequest) AssignResult {
	t.Helper()
	res, err := e.svc.Assign(ctx, req)
	if err != nil || len(res) != 1 {
		t.Fatal(res, err)
	}
	return res[0]
}

func TestAssignAFinishedMigratedDownloadRefilesLinksAndImportsIt(t *testing.T) {
	e, c, sh := assignEnv(t)
	d := migrated(t, e, "aaa", domain.StateCompleted)
	completed := len(e.rec.Of(domain.EvDownloadCompleted))

	dry := one(t, e, AssignRequest{Kind: domain.KindMovie, Targets: []AssignTarget{{ID: d.ID}}, DryRun: true})
	if dry.Status != Planned || dry.Category != "movies" || !reflect.DeepEqual(dry.Links, []domain.ItemRef{mov1}) ||
		dry.Message != "Would file under “movies” and link to 1 item" || len(c.ops) != 0 || len(e.rec.Of(domain.EvDownloadAssigned)) != 0 {
		t.Fatalf("dry run %+v ops %v", dry, c.ops)
	}
	if still, _ := e.svc.Get(ctx, d.ID); still.Category != "radarr" || len(still.Links) != 0 {
		t.Fatalf("dry run changed %+v", still)
	}

	r := one(t, e, AssignRequest{Kind: domain.KindMovie, Targets: []AssignTarget{{ID: d.ID}}})
	if r.Status != Assigned || !r.Imported || r.Message != "Filed under “movies” and linked to 1 item; import started" {
		t.Fatalf("%+v", r)
	}
	if strings.Join(c.ops, ",") != "category:movies" || e.dl.ensured != 1 {
		t.Fatalf("only a category write reaches the client: %v %d", c.ops, e.dl.ensured)
	}
	got, _ := e.svc.Get(ctx, d.ID)
	if got.Category != "movies" || len(got.Links) != 1 || got.Links[0].Item != mov1 || got.Links[0].Status != domain.LinkPending {
		t.Fatalf("stored %+v", got.Download)
	}
	if len(e.rec.Of(domain.EvDownloadCompleted)) != completed+1 {
		t.Fatal("handed to the import once")
	}
	ev := e.rec.Of(domain.EvDownloadAssigned)
	if len(ev) != 1 || ev[0].Actor != "user" || !reflect.DeepEqual(ev[0].Data, domain.DownloadAssignedData{DownloadID: d.ID, Title: d.Title,
		Downloader: "qb", FromKind: domain.KindMovie, ToKind: domain.KindMovie, FromCategory: "radarr", ToCategory: "movies",
		Links: []domain.ItemRef{mov1}, Imported: true}) || len(ev[0].Items) != 1 || ev[0].Items[0].Ref != mov1 {
		t.Fatalf("event %+v", ev)
	}
	if len(sh.queries) != 2 || sh.queries[1] != "movie|"+d.Title+"|" {
		t.Fatalf("shelf asked %v", sh.queries)
	}
}

func TestAssignAQueuedDownloadInItsOwnCategoryOnlyRelinks(t *testing.T) {
	e, c, _ := assignEnv(t)
	d := e.grab(t, "aaa")
	runs := e.jobs.runs
	r := one(t, e, AssignRequest{Kind: domain.KindMovie, Targets: []AssignTarget{{ID: d.ID}}})
	if r.Status != Assigned || r.Imported || len(c.ops) != 0 || e.jobs.runs <= runs {
		t.Fatalf("%+v ops %v", r, c.ops)
	}
}

func TestAmbiguousOrUnnamedMatchesWaitForTheOwner(t *testing.T) {
	e, c, sh := assignEnv(t)
	d := migrated(t, e, "aaa", domain.StateCompleted)
	sh.exact = append(sh.exact, exactMovie(mov2, "Example"))
	r := one(t, e, AssignRequest{Kind: domain.KindMovie, Targets: []AssignTarget{{ID: d.ID}}})
	if r.Status != NeedsConfirmation || len(r.Candidates) != 2 || r.Links == nil || len(r.Links) != 0 {
		t.Fatalf("%+v", r)
	}
	sh.exact = sh.exact[:1]
	pick := []AssignTarget{{ID: d.ID, Items: []domain.ItemRef{mov2}}}
	if r := one(t, e, AssignRequest{Kind: domain.KindMovie, Targets: pick}); r.Status != NeedsConfirmation {
		t.Fatalf("%+v", r)
	}
	if len(c.ops) != 0 || len(e.rec.Of(domain.EvDownloadAssigned)) != 0 {
		t.Fatal("nothing changes before the owner confirms")
	}
	r = one(t, e, AssignRequest{Kind: domain.KindMovie, Targets: pick, Confirm: true})
	if r.Status != Assigned || !reflect.DeepEqual(r.Links, []domain.ItemRef{mov2}) || len(sh.checked) != 2 {
		t.Fatalf("%+v %v", r, sh.checked)
	}
}

func TestAssignFailuresChangeNothing(t *testing.T) {
	e, c, sh := assignEnv(t)
	d := migrated(t, e, "aaa", domain.StateCompleted)
	target := []AssignTarget{{ID: d.ID}}
	fails := func(name string, req AssignRequest, has string) {
		t.Helper()
		r := one(t, e, req)
		if r.Status != AssignFailed || !strings.Contains(r.Message, has) || r.Links == nil {
			t.Errorf("%s: %+v", name, r)
		}
		if got, _ := e.svc.Get(ctx, d.ID); got.Category != "radarr" || len(got.Links) != 0 {
			t.Errorf("%s changed %+v", name, got.Download)
		}
	}
	sh.checkErr = errors.New("no such album")
	fails("bad item", AssignRequest{Kind: domain.KindMusic, Targets: []AssignTarget{{ID: d.ID, Items: []domain.ItemRef{{Kind: domain.KindMusic, ID: 5}}}}}, "no such album")
	sh.checkErr, sh.err = nil, errors.New("library unreadable")
	fails("shelf", AssignRequest{Kind: domain.KindMovie, Targets: target}, "library unreadable")
	sh.err = nil
	fails("books", AssignRequest{Kind: domain.KindBook, Targets: target}, "Books cannot be imported yet")
	fails("unknown", AssignRequest{Kind: domain.KindMovie, Targets: []AssignTarget{{ID: 99}}}, "download not found")
	c.opErr = errors.New("client says no")
	fails("client", AssignRequest{Kind: domain.KindMovie, Targets: target}, "client says no")
	c.opErr = nil
	e.svc.d.Modes = func(k domain.MediaKind) domain.KindMode { return domain.ModeShadow }
	fails("shadow dry run", AssignRequest{Kind: domain.KindMovie, Targets: target, DryRun: true}, "shadow mode")
	if len(e.rec.Of(domain.EvClientShadowed)) != 0 {
		t.Fatal("a dry run records nothing")
	}
	fails("shadow", AssignRequest{Kind: domain.KindMovie, Targets: target}, "shadow mode")
	if len(e.rec.Of(domain.EvClientShadowed)) != 1 {
		t.Fatal("the shadow write is recorded")
	}
	e.svc.d.Modes = nil
	e.svc.d.Plugins = &plugins{ix: e.ix, dls: []Downloader{{Key: "qb", Impl: e.dl}}} // no category writes
	fails("unsupported", AssignRequest{Kind: domain.KindMovie, Targets: target}, "not supported")
	e.svc.d.Plugins = &plugins{ix: e.ix}
	fails("no client", AssignRequest{Kind: domain.KindMovie, Targets: target}, "no usable downloader")
	if strings.Join(c.ops, ",") != "category:movies" {
		t.Fatalf("only the refused write reached the client: %v", c.ops)
	}
}

func TestOnlyLiveDownloadsCanBeAssigned(t *testing.T) {
	e, _, _ := assignEnv(t)
	for _, st := range []domain.DownloadState{domain.StateImporting, domain.StateRemoved} {
		d := e.grab(t, "h"+string(st))
		if st == domain.StateImporting {
			_ = e.svc.Transition(ctx, d.ID, domain.StateCompleted, domain.ActorDownloader, "")
			_ = e.svc.Transition(ctx, d.ID, domain.StateImportPending, domain.ActorImport, "")
		}
		if err := e.svc.Transition(ctx, d.ID, st, domain.ActorImport, ""); err != nil && st == domain.StateImporting {
			t.Fatal(err)
		}
		if st == domain.StateRemoved {
			_ = e.svc.Remove(ctx, d.ID, RemoveOptions{})
		}
		r := one(t, e, AssignRequest{Kind: domain.KindMovie, Targets: []AssignTarget{{ID: d.ID}}})
		if r.Status != AssignFailed || !strings.Contains(r.Message, "can be assigned") {
			t.Errorf("%s: %+v", st, r)
		}
	}
	for st, ok := range assignable {
		if !ok || st == domain.StateImporting || st == domain.StateImported || st == domain.StateRemoved {
			t.Errorf("assignable %s", st)
		}
	}
	if len(assignable) != 7 {
		t.Fatal(len(assignable))
	}
}

func TestAHeldDownloadStaysInHoldAndWaits(t *testing.T) {
	e, c, _ := assignEnv(t)
	d := migrated(t, e, "aaa", domain.StateCompleted)
	if err := e.st.Queue().Reassign(ctx, d.ID, domain.KindMovie, domain.HoldCategory, nil); err != nil {
		t.Fatal(err)
	}
	r := one(t, e, AssignRequest{Kind: domain.KindMovie, Targets: []AssignTarget{{ID: d.ID}}})
	if r.Status != Assigned || r.Category != domain.HoldCategory || r.Imported || len(c.ops) != 0 {
		t.Fatalf("%+v %v", r, c.ops)
	}
	dry := one(t, e, AssignRequest{Kind: domain.KindMovie, Targets: []AssignTarget{{ID: d.ID}}, DryRun: true})
	if dry.Category != domain.HoldCategory {
		t.Fatalf("%+v", dry)
	}
}

func TestAssignWithoutAShelfRefilesOnly(t *testing.T) {
	e, c, _ := assignEnv(t)
	e.svc.d.Shelf = nil
	d := migrated(t, e, "aaa", domain.StateCompleted)
	r := one(t, e, AssignRequest{Kind: domain.KindTV, Targets: []AssignTarget{{ID: d.ID, Items: []domain.ItemRef{ep11}}}, Confirm: true})
	if r.Status != Assigned || !reflect.DeepEqual(r.Links, []domain.ItemRef{ep11}) || strings.Join(c.ops, ",") != "category:tv" {
		t.Fatalf("%+v %v", r, c.ops)
	}
	d2 := migrated(t, e, "bbb", domain.StateCompleted)
	completed := len(e.rec.Of(domain.EvDownloadCompleted))
	r = one(t, e, AssignRequest{Kind: domain.KindTV, Targets: []AssignTarget{{ID: d2.ID}}})
	if r.Status != Assigned || r.Imported || len(r.Links) != 0 || len(e.rec.Of(domain.EvDownloadCompleted)) != completed {
		t.Fatalf("an unlinked download is not imported: %+v", r)
	}
	if got, _ := e.svc.Get(ctx, d2.ID); got.Kind != domain.KindTV || got.Category != "tv" {
		t.Fatalf("%+v", got.Download)
	}
}

func TestAssignRequestsAreChecked(t *testing.T) {
	e, _, _ := assignEnv(t)
	many := make([]AssignTarget, MaxAssign+1)
	for _, req := range []AssignRequest{
		{Kind: "film", Targets: []AssignTarget{{ID: 1}}},
		{Kind: domain.KindMovie},
		{Kind: domain.KindMovie, Targets: many},
	} {
		if _, err := e.svc.Assign(ctx, req); plugin.ClassOf(err) != plugin.ClassConfig {
			t.Errorf("%v: %v", req.Kind, err)
		}
	}
	res, err := e.svc.Assign(ctx, AssignRequest{Kind: domain.KindMovie, Targets: many[:MaxAssign], DryRun: true})
	if err != nil || len(res) != MaxAssign {
		t.Fatal(err)
	}
}

func TestAssignOptions(t *testing.T) {
	e, _, sh := assignEnv(t)
	d := migrated(t, e, "aaa", domain.StateCompleted)
	sh.found = []Candidate{exactMovie(mov2, "Found")}
	o, err := e.svc.AssignOptions(ctx, d.ID, "", "")
	if err != nil || o.Kind != domain.KindMovie || o.Category != "radarr" || o.Downloader != "qb" || o.Title != d.Title ||
		o.Attention == nil || o.Attention.Reason != ReasonUnlinked || o.Parsed.Title != "Example" || o.Parsed.Year != 2021 ||
		len(o.Candidates) != 1 || o.Candidates[0].Item != mov1 {
		t.Fatalf("%+v %v", o, err)
	}
	want := []KindChoice{{Kind: domain.KindMovie, Category: "movies", Mode: domain.ModeActive}, {Kind: domain.KindTV, Category: "tv", Mode: domain.ModeActive},
		{Kind: domain.KindMusic, Category: "music", Mode: domain.ModeActive}, {Kind: domain.KindBook, Category: "books", Mode: domain.ModeActive, Unavailable: "Books cannot be imported yet"}}
	if !reflect.DeepEqual(o.Kinds, want) {
		t.Fatalf("%+v", o.Kinds)
	}
	o, err = e.svc.AssignOptions(ctx, d.ID, domain.KindTV, "exa")
	if err != nil || o.Kind != domain.KindTV || len(o.Candidates) != 1 || o.Candidates[0].Item != mov2 || sh.queries[1] != "tv|"+d.Title+"|exa" {
		t.Fatalf("%+v %v %v", o, err, sh.queries)
	}
	sh.err = errors.New("down")
	if _, err := e.svc.AssignOptions(ctx, d.ID, "", ""); err == nil {
		t.Fatal("shelf error")
	}
	if _, err := e.svc.AssignOptions(ctx, 99, "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	e.svc.d.Shelf = nil
	e.svc.d.Plugins = &plugins{ix: e.ix}
	o, err = e.svc.AssignOptions(ctx, d.ID, "", "")
	if err != nil || o.Candidates == nil || len(o.Candidates) != 0 || o.Kinds[0].Category != "movies" {
		t.Fatalf("no shelf, no client: %+v %v", o, err)
	}
}

func TestAssignHTTP(t *testing.T) {
	e, _, srv := controlEnv(t)
	e.svc.d.Shelf = &fakeShelf{exact: []Candidate{exactMovie(mov1, "Example")}}
	d := migrated(t, e, "aaa", domain.StateCompleted)
	p := "/api/v1/queue/" + itoa(d.ID) + "/assign"
	run(t, srv, []step{
		{"GET", p, "", 200, `"kind":"movie"`},
		{"GET", p + "?kind=tv&q=ex", "", 200, `"kind":"tv"`},
		{"GET", p + "?kind=film", "", 400, "unknown media kind"},
		{"GET", "/api/v1/queue/x/assign", "", 400, ""},
		{"GET", "/api/v1/queue/99/assign", "", 404, "not_found"},
		{"POST", "/api/v1/queue/assign", `{"kind":"film","targets":[{"id":1}]}`, 400, "invalid"},
		{"POST", "/api/v1/queue/assign", `{"bogus":1}`, 400, ""},
		{"POST", "/api/v1/queue/assign", `{"kind":"movie","targets":[{"id":` + itoa(d.ID) + `}],"dryRun":true}`, 200, `"status":"planned"`},
		{"POST", "/api/v1/queue/assign", `{"kind":"movie","targets":[{"id":` + itoa(d.ID) + `}]}`, 200, `"status":"assigned"`},
	})
	if code, _ := doErr(ErrNotAssignable); code != 409 {
		t.Fatal(code)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// doErr is the status and body writeErr gives an error.
func doErr(err error) (int, string) {
	w := httptest.NewRecorder()
	writeErr(w, err)
	return w.Code, w.Body.String()
}

func TestUnlinkedOnlyRefiles(t *testing.T) {
	e, c, sh := assignEnv(t)
	d := migrated(t, e, "aaa", domain.StateCompleted)
	r := one(t, e, AssignRequest{Kind: domain.KindMovie, Targets: []AssignTarget{{ID: d.ID, Unlinked: true}}})
	if r.Status != Assigned || len(r.Links) != 0 || r.Imported || strings.Join(c.ops, ",") != "category:movies" || len(sh.queries) != 0 {
		t.Fatalf("%+v %v %v", r, c.ops, sh.queries)
	}
	d2 := migrated(t, e, "bbb", domain.StateCompleted)
	r = one(t, e, AssignRequest{Kind: domain.KindMovie, Targets: []AssignTarget{{ID: d2.ID, Unlinked: true, Items: []domain.ItemRef{mov1}}}})
	if r.Status != Assigned || len(r.Links) != 1 {
		t.Fatalf("items win over unlinked: %+v", r)
	}
}
