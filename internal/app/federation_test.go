// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// scopedMux serves the routes modules mount, scoped ones included.
type scopedMux struct{ *http.ServeMux }

func (m scopedMux) Handle(pattern string, h http.HandlerFunc) { m.ServeMux.Handle(pattern, h) }

func (m scopedMux) HandleScoped(pattern string, h func(http.ResponseWriter, *http.Request, api.KeyScope)) {
	m.ServeMux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { h(w, r, api.ScopeNone) })
}

type fedApp struct {
	a    *App
	cfg  atomic.Pointer[config.Config]
	jobs *scheduler.Scheduler
	bus  *events.Bus
	srv  *httptest.Server
	logs *syncBuffer
}

func federationConfig(root string, enabled bool) *config.Config {
	c := testConfig(root)
	c.Federation = config.Federation{Enabled: enabled, Node: config.FederationNode{ID: "sa", Name: "SA"}, Mode: "observed-remove",
		PushDelay: 2 * time.Second, SyncInterval: 5 * time.Minute, HintWait: 10 * time.Minute, SearchesPerHour: 30,
		Peers: map[string]config.FederationPeer{"ee": {ID: "ee", Name: "EE", URL: "https://ee.example", Token: config.NewSecret("token-ee"),
			Kinds: []domain.MediaKind{domain.KindMovie}}}}
	return c
}

func startFedApp(t *testing.T, cfg *config.Config) *fedApp {
	t.Helper()
	return startFedAppLogged(t, cfg, io.Discard)
}

// startFedAppLogged starts the app with its log written to out.
func startFedAppLogged(t *testing.T, cfg *config.Config, out io.Writer) *fedApp {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	f := &fedApp{bus: events.New(), jobs: scheduler.New(scheduler.Options{}), logs: &syncBuffer{}}
	t.Cleanup(f.bus.Close)
	f.cfg.Store(cfg)
	a, err := New(ctx, Deps{Config: f.cfg.Load, Store: testkit.Store(t), Bus: f.bus, Health: health.New(f.bus, nil, nil), Jobs: f.jobs,
		HTTP: httpFor{}, Plugins: registry(), UIClients: func() int { return 0 }, Log: slog.New(slog.NewTextHandler(io.MultiWriter(out, f.logs), nil))})
	if err != nil {
		t.Fatal(err)
	}
	f.a = a
	f.jobs.Start(ctx)
	t.Cleanup(func() { _ = f.jobs.Stop(context.Background()) })
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	mux := scopedMux{http.NewServeMux()}
	for _, mount := range a.Mounts() {
		mount(mux)
	}
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fedApp) reconfigure(edit func(*config.Config)) {
	next := *f.cfg.Load()
	next.Federation.Peers = map[string]config.FederationPeer{}
	for k, v := range f.cfg.Load().Federation.Peers {
		next.Federation.Peers[k] = v
	}
	edit(&next)
	f.cfg.Store(&next)
	f.a.OnConfig(&next)
}

func (f *fedApp) sync(t *testing.T, node, token string) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, f.srv.URL+"/federation/v1/sync", strings.NewReader(`{"vector":{}}`))
	if node != "" {
		req.Header.Set(federation.HeaderNode, node)
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := f.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func (f *fedApp) job() (domain.JobState, bool) {
	for _, j := range f.jobs.List() {
		if j.Name == federation.SyncJob {
			return j, true
		}
	}
	return domain.JobState{}, false
}

func TestFederationOffMountsNothingAndSchedulesNothing(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	if _, ok := f.job(); ok {
		t.Fatal("sync job registered while off")
	}
	if code := f.sync(t, "ee", "token-ee"); code != http.StatusNotFound {
		t.Fatalf("peer API answered %d while off", code)
	}
	if f.a.fed.running() {
		t.Fatal("federation started while off")
	}
}

func TestFederationOnServesPeersSchedulesSyncAndCaptures(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), true))
	if code := f.sync(t, "", ""); code != http.StatusUnauthorized {
		t.Fatalf("without a token: %d", code)
	}
	if code := f.sync(t, "ee", "token-ee"); code != http.StatusOK {
		t.Fatalf("with the peer's token: %d", code)
	}
	if j, ok := f.job(); !ok || !j.Enabled || j.Interval != 5*time.Minute {
		t.Fatalf("sync job %+v %v", j, ok)
	}
	if _, _, err := f.a.Movies.Add(context.Background(), movies.AddRequest{TMDBID: 603}); err != nil {
		t.Fatal(err)
	}
	testkit.Eventually(t, 5*time.Second, "the added movie is captured", func() bool {
		_, ok, _ := f.a.d.Store.Federation().Item(context.Background(), "movie:tmdb:603")
		return ok
	})
}

func TestFederationConfigChangesApplyWithoutRestart(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), true))
	f.reconfigure(func(c *config.Config) {
		c.Federation.Peers["ff"] = config.FederationPeer{ID: "ff", URL: "https://ff.example", Token: config.NewSecret("token-ff"),
			Kinds: []domain.MediaKind{domain.KindMovie}}
		p := c.Federation.Peers["ee"]
		p.Token = config.NewSecret("token-ee-2")
		c.Federation.Peers["ee"] = p
		c.Federation.SyncInterval = time.Minute
	})
	if code := f.sync(t, "ff", "token-ff"); code != http.StatusOK {
		t.Fatalf("added peer: %d", code)
	}
	if code := f.sync(t, "ee", "token-ee"); code != http.StatusUnauthorized {
		t.Fatalf("old token: %d", code)
	}
	if j, _ := f.job(); j.Interval != time.Minute {
		t.Fatalf("interval %v", j.Interval)
	}
	f.reconfigure(func(c *config.Config) { delete(c.Federation.Peers, "ff") })
	if code := f.sync(t, "ff", "token-ff"); code != http.StatusUnauthorized {
		t.Fatalf("removed peer: %d", code)
	}
	f.reconfigure(func(c *config.Config) { c.Federation.Enabled = false })
	if code := f.sync(t, "ee", "token-ee-2"); code != http.StatusNotFound {
		t.Fatalf("after turning off: %d", code)
	}
	if j, _ := f.job(); j.Enabled {
		t.Fatal("sync job still enabled")
	}
	f.reconfigure(func(c *config.Config) { c.Federation.Enabled = true })
	if code := f.sync(t, "ee", "token-ee-2"); code != http.StatusOK {
		t.Fatalf("after turning on again: %d", code)
	}
	if j, _ := f.job(); !j.Enabled {
		t.Fatal("sync job not enabled again")
	}
}

func TestAChangedNodeIDTurnsFederationOffWithAConfigError(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), true))
	f.reconfigure(func(c *config.Config) { c.Federation.Node.ID = "other" })
	if code := f.sync(t, "ee", "token-ee"); code != http.StatusNotFound {
		t.Fatalf("still serving: %d", code)
	}
	if h, ok := f.a.d.Health.Get(federation.ConfigRef); !ok || h.Status == domain.HealthOK {
		t.Fatalf("health %+v", h)
	}
}

// routeRecorder records which routes a module mounts authenticated and
// which it mounts with its own refusal.
type routeRecorder struct{ authed, scoped []string }

func (r *routeRecorder) Handle(pattern string, _ http.HandlerFunc) {
	r.authed = append(r.authed, pattern)
}

func (r *routeRecorder) HandleScoped(pattern string, _ func(http.ResponseWriter, *http.Request, api.KeyScope)) {
	r.scoped = append(r.scoped, pattern)
}

func TestTheFederationPageAPIIsMountedBehindAuthentication(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), true))
	rec := &routeRecorder{}
	f.a.mountFederation(rec)
	for _, want := range []string{"GET /api/v1/federation", "GET /api/v1/federation/changes", "POST /api/v1/federation/sync",
		"POST /api/v1/federation/peers/{id}/forget", "POST /api/v1/federation/offers/accept"} {
		if !slices.Contains(rec.authed, want) {
			t.Fatalf("%s is not mounted authenticated: %v", want, rec.authed)
		}
	}
	if slices.ContainsFunc(rec.scoped, func(p string) bool { return strings.HasPrefix(p, "/api/") }) {
		t.Fatalf("an owner route does its own refusal: %v", rec.scoped)
	}
	status := func() federation.Status {
		resp, err := f.srv.Client().Get(f.srv.URL + "/api/v1/federation")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var st federation.Status
		if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	if st := status(); !st.Enabled || len(st.Peers) != 1 || st.Peers[0].ID != "ee" {
		t.Fatalf("status %+v", st)
	}
	f.reconfigure(func(c *config.Config) { c.Federation.Enabled = false })
	if st := status(); st.Enabled || st.Node.ID != "sa" {
		t.Fatalf("status while off %+v", st)
	}
}

func TestMCPFederationAnswersOffWhileTheFederationIsOff(t *testing.T) {
	a := &App{d: Deps{Config: func() *config.Config {
		return &config.Config{Federation: config.Federation{Node: config.FederationNode{Name: "Home"}}}
	}}}
	m := mcpFederation{a}
	st, err := m.Status(context.Background())
	tr, _ := m.Transfers(context.Background())
	of, _ := m.Offers(context.Background())
	if err != nil || st.Enabled || st.Node.Name != "Home" || len(tr) != 0 || len(of) != 0 {
		t.Fatalf("%+v %v %v %v", st, err, tr, of)
	}
}

func TestTheFederationSearchesThroughEachKindsAutomation(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), true))
	s := fedSearch{f.a}
	ctx := context.Background()
	if err := s.Search(ctx, domain.ItemRef{Kind: domain.KindMovie, ID: 1}); err != nil {
		t.Fatalf("a movie search is queued with the movie automation: %v", err)
	}
	if err := s.Search(ctx, domain.ItemRef{Kind: domain.KindTV, ID: 404}); err == nil {
		t.Fatal("a search for an unknown series reports it")
	}
	if err := s.Search(ctx, domain.ItemRef{Kind: domain.KindMusic, ID: 404}); err == nil {
		t.Fatal("a search for an unknown artist reports it")
	}
	if err := s.Search(ctx, domain.ItemRef{Kind: domain.KindBook, ID: 1}); err != nil {
		t.Fatalf("a kind without automation has nothing to search: %v", err)
	}
}

func TestAChangedMergeModeRestartsTheFederation(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), true))
	before := f.a.fed.current()
	f.reconfigure(func(c *config.Config) { c.Federation.SyncInterval = time.Minute })
	if f.a.fed.current() != before {
		t.Fatal("an unrelated change restarted the federation")
	}
	f.reconfigure(func(c *config.Config) { c.Federation.Mode = "grow-only" })
	if now := f.a.fed.current(); now == nil || now == before {
		t.Fatalf("a new merge mode kept the old service: %v", now)
	}
}

func TestTheSyncJobReachesEachPeerOnlyWhileTheFederationRuns(t *testing.T) {
	var hits atomic.Int32
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.Error(w, "no", http.StatusServiceUnavailable)
	}))
	t.Cleanup(peer.Close)
	cfg := federationConfig(t.TempDir(), false)
	p := cfg.Federation.Peers["ee"]
	p.URL, p.InsecureLan = peer.URL, true
	cfg.Federation.Peers["ee"] = p
	f := startFedApp(t, cfg)
	if err := f.a.fed.sync(context.Background()); err != nil || hits.Load() != 0 {
		t.Fatalf("a stopped federation synced: %v, %d requests", err, hits.Load())
	}
	f.reconfigure(func(c *config.Config) { c.Federation.Enabled = true })
	if err := f.a.fed.sync(context.Background()); err != nil || hits.Load() == 0 {
		t.Fatalf("a running federation did not reach its peer: %v, %d requests", err, hits.Load())
	}
}

func TestAMovieWaitingInTheFederationSearchQueueIsDeferred(t *testing.T) {
	ctx := context.Background()
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	movie := domain.ItemRef{Kind: domain.KindMovie, ID: 1}
	if f.a.fed.deferred(ctx, movie) {
		t.Fatal("deferred while the federation is off")
	}
	f.reconfigure(func(c *config.Config) { c.Federation.Enabled = true })
	added, _, err := f.a.Movies.Add(ctx, movies.AddRequest{TMDBID: 603})
	if err != nil {
		t.Fatal(err)
	}
	movie.ID = added.ID
	var key string
	testkit.Eventually(t, 5*time.Second, "the added movie is captured", func() bool {
		o, ok, _ := f.a.d.Store.Federation().ObservedByLocal(ctx, string(domain.KindMovie), movie.ID)
		key = o.ItemKey
		return ok
	})
	if f.a.fed.deferred(ctx, movie) {
		t.Fatal("deferred before it was queued")
	}
	if err := f.a.d.Store.Federation().QueueSearch(ctx, store.FedSearch{ItemKey: key, Due: time.Now().Add(time.Hour), Reason: "hint-wait"}); err != nil {
		t.Fatal(err)
	}
	if !f.a.fed.deferred(ctx, movie) {
		t.Fatal("a queued movie is searched now")
	}
}

func TestTheFederationKnowsOnlyTheQualityProfilesThatExist(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	p := fedProfiles{f.a}
	if !p.Known(domain.KindMovie, p.Default(domain.KindMovie)) {
		t.Fatal("the default profile is unknown")
	}
	if p.Known(domain.KindMovie, "no-such-profile") {
		t.Fatal("an invented profile is known")
	}
}

func TestTheFederationReadsAMoviesImportedFiles(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	ctx := context.Background()
	item := domain.ItemRef{Kind: domain.KindMovie, ID: 5}
	if _, err := f.a.d.Store.Library().SaveFile(ctx, domain.LibraryFile{Item: item, Path: "/m/a.mkv", Size: 3}); err != nil {
		t.Fatal(err)
	}
	files, err := fedLibrary{f.a}.FilesOf(ctx, item)
	if err != nil || len(files) != 1 || files[0].Path != "/m/a.mkv" {
		t.Fatalf("%+v %v", files, err)
	}
}
