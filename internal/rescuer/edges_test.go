// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/rotator"
)

var arrival = domain.ItemRef{Kind: domain.KindMovie, ID: 2}

// second prioritises download 5, another film, beside priority 1.
func (e *env) second() {
	e.t.Helper()
	e.q.add(5, "Arrival.2016.2160p", l2160, arrival)
	e.running(5, 3, 0)
	e.prioritise(5)
}

func (e *env) ended() []int64 {
	var out []int64
	for _, d := range e.events(domain.EvPriorityEnded) {
		out = append(out, d.DownloadID)
	}
	return out
}

func TestAnImportWithoutItemsStillEndsItsOwnPriority(t *testing.T) {
	e := newEnv(t)
	e.q.add(1, "Dune", l2160, dune)
	e.prioritise(1)
	e.second()
	e.svc.OnEvent(context.Background(), domain.Event{Type: domain.EvImportCompleted, Data: domain.ImportOutcome{DownloadID: 1}})
	if got := e.ended(); !reflect.DeepEqual(got, []int64{1}) {
		t.Fatalf("ended %v", got)
	}
}

func TestTheOldDownloadImportingEndsTheRacingPriorityOnly(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.starve()
	e.second()
	e.svc.OnEvent(context.Background(), domain.Event{Type: domain.EvImportCompleted, Data: domain.ImportOutcome{DownloadID: 1}})
	if got := e.ended(); !reflect.DeepEqual(got, []int64{2}) || len(e.svc.prios) != 1 {
		t.Fatalf("ended %v, left %v", got, e.svc.prios)
	}
}

func TestAnEpisodeRemovedEndsTheDownloadLinkingIt(t *testing.T) {
	e := episodes(t)
	e.svc.OnEvent(context.Background(), domain.Event{Type: domain.EvItemDeleted, Items: []domain.EventItem{{Ref: ep1}}})
	if len(e.svc.prios) != 0 {
		t.Fatal("the priority outlived its episode")
	}
}

func TestALoserLeavingARaceOfThreeIsForgotten(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.starve()
	e.running(2, 0, 0)
	e.k.found = append(e.k.found, decided("h", 1080, 60, qualityQ))
	e.minutes(11, 0)
	if _, err := e.svc.Answer(context.Background(), 1, AnswerLevel, "1080p", "x"); err != nil {
		t.Fatal(err)
	}
	e.svc.OnEvent(context.Background(), domain.Event{Type: domain.EvDownloadFailed, Data: domain.DownloadEventData{DownloadID: 1}})
	pairs, err := e.st.Priorities().Pairs(context.Background())
	if err != nil || len(pairs) != 2 || pairs[0].DownloadID == 1 || pairs[1].DownloadID == 1 {
		t.Fatalf("pairs = %+v %v", pairs, err)
	}
}

func TestADownloadOutsideAnyRaceTouchesNoPairs(t *testing.T) {
	e := newEnv(t)
	_ = e.st.Close()
	e.svc.OnEvent(context.Background(), domain.Event{Type: domain.EvDownloadRemoved, Data: domain.DownloadEventData{DownloadID: 42}})
	if strings.Contains(e.logs.String(), "leave") {
		t.Fatalf("logs: %s", e.logs.String())
	}
}

func TestWarnSkipsNothingAndCancellation(t *testing.T) {
	e := newEnv(t)
	e.svc.warn("quiet", nil)
	e.svc.warn("cancelled", context.Canceled)
	if e.logs.Len() != 0 {
		t.Fatalf("logs: %s", e.logs.String())
	}
	e.svc.warn("loud", errBoom)
	if !strings.Contains(e.logs.String(), "priority: loud") || !strings.Contains(e.logs.String(), "boom") {
		t.Fatalf("logs: %s", e.logs.String())
	}
}

func TestSortedIsTheLatestPinFirstThenById(t *testing.T) {
	e := newEnv(t)
	e.svc.prios = map[int64]rescue.Priority{2: {ID: 2, PinnedAt: t0}, 1: {ID: 1, PinnedAt: t0}, 3: {ID: 3, PinnedAt: t0.Add(time.Second)}}
	var ids []int64
	for _, p := range e.svc.sorted() {
		ids = append(ids, p.ID)
	}
	if !reflect.DeepEqual(ids, []int64{3, 1, 2}) {
		t.Fatalf("order %v", ids)
	}
}

func TestRestartIgnoresAnotherReleaseAddedLater(t *testing.T) {
	e := interrupted(t, func(e *env) {
		d := e.q.add(2, "Something.Else", l2160, dune)
		d.DownloadID = "zzz"
		e.q.dls[2] = d
	})
	if len(e.k.grabs) != 1 || e.priority(1).DownloadID == 2 {
		t.Fatalf("grabs %v, priority %+v", e.k.grabRels, e.priority(1))
	}
}

func TestRestartAsksTheClientWithoutCategoriesForAMissingDownload(t *testing.T) {
	e := interrupted(t, func(e *env) { delete(e.q.dls, 1) })
	if !reflect.DeepEqual(e.mv.holdCats, [][]string{{}}) {
		t.Fatalf("categories %q", e.mv.holdCats)
	}
}

func TestConnectedIsTheQueuesSeeders(t *testing.T) {
	e := newEnv(t)
	d := e.q.add(1, "Dune", l2160, dune)
	d.Seeders = 3
	e.q.dls[1] = d
	p := rescue.Priority{DownloadID: 1}
	if got := e.svc.connected(context.Background(), p); got != 3 {
		t.Fatalf("connected %d", got)
	}
	e.q.err = errBoom
	if got := e.svc.connected(context.Background(), p); got != 0 {
		t.Fatalf("connected on error %d", got)
	}
}

func TestStoredAnswersAreDecidedAgainOnceTenMinutesOld(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.starve()
	p := e.priority(1)
	e.now = e.now.Add(answersFresh)
	n := len(e.k.searches)
	e.svc.mu.Lock()
	ds := e.svc.decided(context.Background(), p)
	e.svc.mu.Unlock()
	if len(ds) != 1 || len(e.k.searches) != n+1 || e.k.searches[n].fresh {
		t.Fatalf("searches %+v", e.k.searches[n:])
	}
}

func TestRefreshAsksAnewOnceTenMinutesOldUnlessUnreachable(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.starve()
	e.svc.d.Budget = rescue.Budget{PerItem: time.Minute, PerHour: 100}
	p := e.priority(1)
	ctx := context.Background()
	e.now = e.now.Add(answersFresh)
	n := len(e.k.searches)
	e.svc.mu.Lock()
	e.svc.refresh(ctx, &p)
	e.svc.mu.Unlock()
	if len(e.k.searches) != n+1 || !e.k.searches[n].fresh || !p.Searched.Equal(e.now) {
		t.Fatalf("searches %+v, searched %v", e.k.searches[n:], p.Searched)
	}
	searched := p.Searched
	e.k.sum = automation.Summary{Indexers: 1, Failed: 1}
	e.now = e.now.Add(answersFresh)
	e.svc.mu.Lock()
	e.svc.refresh(ctx, &p)
	e.svc.mu.Unlock()
	if !p.Searched.Equal(searched) {
		t.Fatalf("an unreachable search counted: %v", p.Searched)
	}
}

func TestDedupeKeepsTheFirstOfEachRelease(t *testing.T) {
	got := dedupe([]automation.Decided{decided("a", 1080, 1), decided("a", 720, 2), decided("b", 1080, 3)})
	if len(got) != 2 || got[0].Release.Seeders != 1 || got[1].Release.ID != "b" {
		t.Fatalf("%+v", got)
	}
}

func TestDownloadViewTakesWhatTheQueueAndClientKnow(t *testing.T) {
	e := newEnv(t)
	d := e.q.add(1, "Dune.Queue", l2160, dune)
	d.Seeders, d.Progress = 5, 0.5
	e.q.dls[1] = d
	ctx := context.Background()
	v := e.svc.downloadView(ctx, 1, domain.KindMovie, "Dune", map[int64]rotator.Seen{1: {Live: rotation.Live{Seeders: 9}}})
	if v.Title != "Dune.Queue" || v.Progress != 0.5 || v.Seeders.Connected != 5 {
		t.Fatalf("view %+v", v)
	}
	if v := e.svc.downloadView(ctx, 9, domain.KindMovie, "Gone", nil); v.Title != "Gone" || v.Kind != domain.KindMovie {
		t.Fatalf("missing %+v", v)
	}
	e.q.err = errBoom
	if v := e.svc.downloadView(ctx, 1, domain.KindTV, "Kept", nil); v.Title != "Kept" || v.Seeders.Connected != 0 {
		t.Fatalf("on error %+v", v)
	}
}
