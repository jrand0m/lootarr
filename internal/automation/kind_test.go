// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// kindEnv is a kind wired to the core: the scope of an item is its id, and
// a release is accepted unless its title says otherwise.
type kindEnv struct {
	ops     KindOps[int64]
	mu      *sync.Mutex
	ix      *fakeIndexer
	q       *fakeQueue
	rec     *testkit.Recorder
	log     *bytes.Buffer
	grabs   []grabCall
	ran     []int64
	decided []int64
	warned  []string
}

type grabCall struct {
	sc       int64
	title    string
	origin   domain.SearchOrigin
	override bool
	to       domain.ObjectKey
}

var errNoItem = errors.New("no such item")

func newKindEnv(t *testing.T) *kindEnv {
	t.Helper()
	k := &kindEnv{mu: &sync.Mutex{}, ix: &fakeIndexer{}, q: &fakeQueue{grabbed: map[string]bool{}}, rec: &testkit.Recorder{}, log: &bytes.Buffer{}}
	now := func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
	k.ops = KindOps[int64]{Kind: domain.KindMusic, Log: slog.New(slog.NewTextHandler(k.log, nil)), Now: now,
		Indexers: func() []Indexer { return []Indexer{{Key: "ix", Impl: k.ix}} }, Recent: NewRecent(nil, now), Lock: k.mu, Item: "album",
		Warn:  k.warn,
		Scope: k.scope, Decide: k.decide, Grab: k.grab, Run: k.run, Request: k.request,
		Blocklist: blocked{"blocked"}, Queue: k.q, Payload: decide.PayloadPolicy{},
		SearchWanted: func(_ context.Context, ids []int64) Searched { return Searched{Searches: len(ids) * 2} },
		Publish: func(t domain.EventType, actor string, items []domain.EventItem, data any) {
			_, _ = k.rec.Publish(domain.Event{Type: t, Actor: actor, Items: items, Data: data})
		}}
	return k
}

type blocked struct{ title string }

func (b blocked) Has(_ context.Context, _ domain.ItemRef, id domain.ReleaseIdentity) (bool, error) {
	return id.GUID == "g-"+b.title, nil
}

func (k *kindEnv) warn(msg string, err error, args ...any) {
	if err != nil {
		k.warned = append(k.warned, msg+" "+err.Error()+" "+args[0].(string))
	}
}

func (k *kindEnv) scope(_ context.Context, id int64) (int64, error) {
	if id <= 0 {
		return 0, errNoItem
	}
	return id, nil
}

func (k *kindEnv) decide(_ context.Context, sc int64, rel domain.Release) Decided {
	k.decided = append(k.decided, sc)
	d := domain.Decision{ReleaseID: rel.ID, Accepted: !strings.HasPrefix(rel.Title, "bad")}
	switch {
	case strings.HasPrefix(rel.Title, "bad-never"):
		d.Override = domain.OverrideNever
	case strings.HasPrefix(rel.Title, "bad-confirm"):
		d.Override = domain.OverrideConfirm
	case strings.HasPrefix(rel.Title, "bad"):
		d.Override = domain.OverrideAllowed
	}
	return NewDecided(rel, d)
}

func (k *kindEnv) grab(_ context.Context, sc int64, d Decided, origin domain.SearchOrigin, override bool, to domain.ObjectKey) (domain.Grab, error) {
	k.grabs = append(k.grabs, grabCall{sc, d.Release.Title, origin, override, to})
	return domain.Grab{ID: sc}, nil
}

func (k *kindEnv) run(_ context.Context, sc int64, origin domain.SearchOrigin) Summary {
	if k.mu.TryLock() {
		k.mu.Unlock()
		panic("a search ran without the lock")
	}
	k.ran = append(k.ran, sc)
	return Summary{Indexers: 1, Releases: int(sc), Grabbed: string(origin)}
}

func (k *kindEnv) request(sc int64, origin domain.SearchOrigin) domain.SearchRequest {
	return domain.SearchRequest{Text: "item", Origin: origin}
}

func TestCollectDecidesEachReleaseOnceWithinTheScopeAndRemembersIt(t *testing.T) {
	k := newKindEnv(t)
	k.ix.rels = []domain.Release{rel("one", 1, 1), rel("one", 1, 1), rel("two", 2, 1)}
	ds, sum := k.ops.Collect(ctx, 7, domain.SearchRequest{}, NopEmitter)
	if len(ds) != 2 || sum.Releases != 2 || len(k.decided) != 2 || k.decided[0] != 7 {
		t.Fatalf("decided %v of %d releases, scopes %v", ds, sum.Releases, k.decided)
	}
	if _, ok := k.ops.Recent.Get(ctx, "id-two"); !ok {
		t.Fatal("the release was not remembered for a grab by hand")
	}
}

func TestSearchRunsOneSearchUnderTheLock(t *testing.T) {
	k := newKindEnv(t)
	sum, err := k.ops.Search(ctx, 3, domain.OriginAutomatic)
	if err != nil || sum.Searches != 1 || sum.Releases != 3 || sum.Grabbed != string(domain.OriginAutomatic) || len(k.ran) != 1 {
		t.Fatalf("%+v %v ran %v", sum, err, k.ran)
	}
	if !k.mu.TryLock() {
		t.Fatal("the lock is still held after the search")
	}
}

func TestSearchRefusesADisabledKindAndAnUnknownItem(t *testing.T) {
	k := newKindEnv(t)
	if sum, err := k.ops.Search(ctx, 0, domain.OriginAutomatic); !errors.Is(err, errNoItem) || sum.Searches != 0 {
		t.Fatalf("unknown item: %+v %v", sum, err)
	}
	k.ops.Modes = modeIs(domain.ModeDisabled)
	var me domain.ModeError
	if sum, err := k.ops.Search(ctx, 3, domain.OriginAutomatic); !errors.As(err, &me) || me.Kind != domain.KindMusic || sum.Searches != 0 {
		t.Fatalf("disabled: %+v %v", sum, err)
	}
	if len(k.ran) != 0 {
		t.Fatalf("a refused search ran: %v", k.ran)
	}
}

func TestInteractiveExplainsWhatAutomaticSearchWouldDo(t *testing.T) {
	k := newKindEnv(t)
	k.ix.rels = []domain.Release{rel("good", 5, 1), rel("bad", 9, 1)}
	sum, err := k.ops.Interactive(ctx, 4, NopEmitter)
	if err != nil || sum.Releases != 2 || sum.Accepted != 1 || sum.Automation == nil || sum.Automation.Pick != "id-good" ||
		sum.Automation.Mode != domain.ModeActive || len(k.decided) != 2 || k.decided[0] != 4 {
		t.Fatalf("%+v %v decided %v", sum, err, k.decided)
	}
	if _, err := k.ops.Interactive(ctx, 0, NopEmitter); !errors.Is(err, errNoItem) {
		t.Fatalf("unknown item: %v", err)
	}
	k.ops.Modes = modeIs(domain.ModeDisabled)
	if _, err := k.ops.Interactive(ctx, 4, NopEmitter); err == nil {
		t.Fatal("a disabled kind searched")
	}
}

func TestInteractiveInShadowModeSaysWhatWouldBeGrabbed(t *testing.T) {
	k := newKindEnv(t)
	k.ops.Modes = modeIs(domain.ModeShadow)
	k.ix.rels = []domain.Release{rel("good", 5, 1)}
	sum, err := k.ops.Interactive(ctx, 4, NopEmitter)
	if err != nil || sum.Automation == nil || sum.Automation.Mode != domain.ModeShadow {
		t.Fatalf("%+v %v", sum, err)
	}
}

func TestAGrabByHandDecidesTheRecentReleaseAgain(t *testing.T) {
	k := newKindEnv(t)
	k.ix.rels = []domain.Release{rel("good", 5, 1), rel("bad", 1, 1), rel("bad-confirm", 1, 1), rel("bad-never", 1, 1)}
	k.ops.Collect(ctx, 2, domain.SearchRequest{}, NopEmitter)

	g, d, err := k.ops.GrabRelease(ctx, 2, "id-good", false, "client")
	if err != nil || g.ID != 2 || !d.Decision.Accepted || len(k.grabs) != 1 ||
		k.grabs[0] != (grabCall{2, "good", domain.OriginInteractive, false, "client"}) {
		t.Fatalf("%v %+v %v %+v", g, d, err, k.grabs)
	}
	if _, _, err := k.ops.GrabRelease(ctx, 2, "id-bad", false, ""); err != nil || !k.grabs[1].override {
		t.Fatalf("an allowed override: %v %+v", err, k.grabs)
	}
	if _, d, err := k.ops.GrabRelease(ctx, 2, "id-bad-confirm", false, ""); !errors.Is(err, ErrNeedsConfirm) || d.Release.Title != "bad-confirm" {
		t.Fatalf("confirm: %v %+v", err, d)
	}
	if _, _, err := k.ops.GrabRelease(ctx, 2, "id-bad-confirm", true, ""); err != nil {
		t.Fatalf("confirmed: %v", err)
	}
	if _, _, err := k.ops.GrabRelease(ctx, 2, "id-bad-never", true, ""); !errors.Is(err, ErrRefused) {
		t.Fatalf("never: %v", err)
	}
	if len(k.grabs) != 3 {
		t.Fatalf("grabs %+v", k.grabs)
	}
}

func TestAGrabByHandNeedsAKnownItemAndARecentRelease(t *testing.T) {
	k := newKindEnv(t)
	if _, _, err := k.ops.GrabRelease(ctx, 0, "id-good", false, ""); !errors.Is(err, errNoItem) {
		t.Fatalf("unknown item: %v", err)
	}
	if _, d, err := k.ops.GrabRelease(ctx, 2, "id-gone", false, ""); !errors.Is(err, ErrUnknownRelease) || d.Release.Title != "" {
		t.Fatalf("unknown release: %v %+v", err, d)
	}
	if len(k.grabs) != 0 || len(k.decided) != 0 {
		t.Fatalf("grabbed %v decided %v", k.grabs, k.decided)
	}
}

func TestDecidingARecentReleaseGrabsNothing(t *testing.T) {
	k := newKindEnv(t)
	k.ix.rels = []domain.Release{rel("bad-confirm", 1, 1)}
	k.ops.Collect(ctx, 2, domain.SearchRequest{}, NopEmitter)
	k.decided = nil
	if d, err := k.ops.DecideRelease(ctx, 2, "id-bad-confirm"); err != nil || d.Release.Title != "bad-confirm" || d.Decision.Accepted ||
		d.Decision.Override != domain.OverrideConfirm || len(k.decided) != 1 || len(k.grabs) != 0 {
		t.Fatalf("%+v %v decided %v grabs %v", d, err, k.decided, k.grabs)
	}
	if _, err := k.ops.DecideRelease(ctx, 2, "id-gone"); !errors.Is(err, ErrUnknownRelease) {
		t.Fatalf("unknown release: %v", err)
	}
	if _, err := k.ops.DecideRelease(ctx, 0, "id-bad-confirm"); !errors.Is(err, errNoItem) {
		t.Fatalf("unknown item: %v", err)
	}
	k.ops.Modes = modeIs(domain.ModeDisabled)
	var me domain.ModeError
	if _, err := k.ops.DecideRelease(ctx, 2, "id-bad-confirm"); !errors.As(err, &me) || len(k.decided) != 1 {
		t.Fatalf("disabled: %v decided %v", err, k.decided)
	}
}

func TestLookupsFillTheDecisionContext(t *testing.T) {
	k := newKindEnv(t)
	pol, err := decide.NewPayloadPolicy("xyz")
	if err != nil {
		t.Fatal(err)
	}
	k.ops.Payload = pol
	ref := domain.ItemRef{Kind: domain.KindMusic, ID: 5}
	p := mustProfile(t)
	k.q.queued = []string{"WEBDL-1080p"}
	c := k.ops.Lookups(ctx, ref, rel("plain", 1, 1), p, qualityID(t, "Bluray-1080p"))
	if c.Blocklisted || c.GrabbedBefore || c.QueuedEqualOrBetter || !c.Now.Equal(k.ops.Now()) || !reflect.DeepEqual(c.Payload, pol) {
		t.Fatalf("plain release: %+v", c)
	}
	k.q.grabbed["blocked"] = true
	k.q.queued = []string{"Bluray-1080p"}
	c = k.ops.Lookups(ctx, ref, rel("blocked", 1, 1), p, qualityID(t, "WEBDL-1080p"))
	if !c.Blocklisted || !c.GrabbedBefore || !c.QueuedEqualOrBetter {
		t.Fatalf("blocked release: %+v", c)
	}
	k.q.queued = nil
	if c = k.ops.Lookups(ctx, ref, rel("plain", 1, 1), p, qualityID(t, "WEBDL-1080p")); c.QueuedEqualOrBetter {
		t.Fatal("an empty queue counted as an equal or better download")
	}
	if len(k.warned) != 0 {
		t.Fatalf("warned %v", k.warned)
	}
}

// qualityID is the id of the ladder quality named name.
func qualityID(t *testing.T, name string) decide.QualityID {
	t.Helper()
	for _, q := range decide.Ladder() {
		if q.Name == name {
			return q.ID
		}
	}
	t.Fatalf("no quality %q", name)
	return ""
}

func TestAnUnreadableQueueIsNeverTakenForAnEqualOrBetterRelease(t *testing.T) {
	k := newKindEnv(t)
	k.ops.Queue = brokenQueue{k.q}
	p := mustProfile(t)
	c := k.ops.Lookups(ctx, domain.ItemRef{Kind: domain.KindMusic, ID: 5}, rel("plain", 1, 1), p, qualityID(t, "WEBDL-1080p"))
	if c.QueuedEqualOrBetter {
		t.Fatal("an unreadable queue counted as an equal or better download")
	}
	if len(k.warned) != 1 || !strings.HasPrefix(k.warned[0], "decision lookups queue unreadable album") {
		t.Fatalf("warned %v", k.warned)
	}
}

func TestABundleSearchesLogsAndAnnouncesItsCost(t *testing.T) {
	k := newKindEnv(t)
	parent := domain.EventItem{Ref: domain.ItemRef{Kind: domain.KindMusic, ID: 9}, Title: "Example Artist"}
	k.ops.Bundle(ctx, parent, []int64{1, 2}, nil, "bundled search", "artist", "albums")
	evs := k.rec.Of(domain.EvSearchBundled)
	if len(evs) != 1 || evs[0].Actor != "automation" || len(evs[0].Items) != 1 || evs[0].Items[0].Title != "Example Artist" {
		t.Fatalf("events %+v", evs)
	}
	data := evs[0].Data.(domain.SearchBundledData)
	if data.Items != 2 || data.Searches != 4 || data.Indexers != 1 {
		t.Fatalf("data %+v", data)
	}
	line := k.log.String()
	for _, want := range []string{`msg="bundled search"`, `artist="Example Artist"`, "albums=2", "searches=4", "sent=0", "stored=0", "withoutStored=0"} {
		if !strings.Contains(line, want) {
			t.Fatalf("log %q lacks %q", line, want)
		}
	}
	if strings.Contains(line, "seasons") {
		t.Fatalf("seasons logged without any: %q", line)
	}
	k.ops.Bundle(ctx, parent, []int64{1}, []int{2}, "bundled search", "series", "episodes")
	if !strings.Contains(k.log.String(), "seasons=[2]") {
		t.Fatalf("one season not logged: %q", k.log.String())
	}
	k.ops.Bundle(ctx, parent, []int64{1}, []int{2, 3}, "bundled search", "series", "episodes")
	if !strings.Contains(k.log.String(), "seasons=\"[2 3]\"") {
		t.Fatalf("seasons not logged: %q", k.log.String())
	}
}

func TestABundleWithoutIDsOrSearchesRunsNothing(t *testing.T) {
	k := newKindEnv(t)
	parent := domain.EventItem{Title: "Example Artist"}
	k.ops.Bundle(ctx, parent, nil, nil, "bundled search", "artist", "albums")
	k.ops.Modes = modeIs(domain.ModeDisabled)
	k.ops.Bundle(ctx, parent, []int64{1}, nil, "bundled search", "artist", "albums")
	if len(k.rec.All()) != 0 || k.log.Len() != 0 {
		t.Fatalf("events %v log %q", k.rec.All(), k.log.String())
	}
}

func TestDefaultedFillsOnlyWhatIsMissingBeforeBuilding(t *testing.T) {
	var now func() time.Time
	var log *slog.Logger
	got := Defaulted(&now, &log, func() bool { return now != nil && log == slog.Default() })
	if !got || time.Since(now()) > time.Minute {
		t.Fatal("the clock and logger were not filled before building")
	}
	at := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	mine, l := func() time.Time { return at }, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	now, log = mine, l
	Defaulted(&now, &log, func() int { return 0 })
	if !now().Equal(at) || log != l {
		t.Fatal("a given clock or logger was replaced")
	}
}

func TestAKindsSearchesWaitForItsStorage(t *testing.T) {
	k := newKindEnv(t)
	gone := true
	k.ops.Storage = testkit.TakeAway(&gone, "/music", domain.KindMusic)
	if _, err := k.ops.Search(ctx, 3, domain.OriginAutomatic); !errors.Is(err, domain.ErrStorageAway) || len(k.ran) != 0 {
		t.Fatalf("%v %v", err, k.ran)
	}
	k.ops.Bundle(ctx, domain.EventItem{Title: "A"}, []int64{1}, nil, "bundled search", "artist", "albums")
	if len(k.rec.All()) != 0 {
		t.Fatal(k.rec.All())
	}
	if _, err := k.ops.Interactive(ctx, 4, NopEmitter); err != nil {
		t.Fatal(err)
	}
}
