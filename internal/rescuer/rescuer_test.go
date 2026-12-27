// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rotator"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestPrioritisePinsScrapesAndTells(t *testing.T) {
	e := newEnv(t)
	if e.jobs.on[Job] {
		t.Fatal("the watch runs with nothing prioritised")
	}
	e.q.add(1, "Dune.Part.Two.2160p", l2160, dune)
	e.running(1, 0, 10*mib)
	e.mv.scrape[1] = rotator.Scraped{Seeders: 0, OK: true}
	e.mv.noQueue = map[int64]bool{1: true}
	v := e.prioritise(1)
	if v.ID == 0 || v.DownloadID != 1 || v.Step != "pinned" || v.Title != "Dune.Part.Two.2160p" || !reflect.DeepEqual(v.Item, duneItem) {
		t.Fatalf("view = %+v", v)
	}
	if v.Seeders.Scraped == nil || *v.Seeders.Scraped != 0 || !v.Seeders.ScrapedAt.Equal(t0) {
		t.Fatalf("scrape = %+v", v.Seeders)
	}
	if !e.jobs.on[Job] {
		t.Fatal("the watch is off")
	}
	if !reflect.DeepEqual(e.mv.pins, [][]int64{{1}}) || !reflect.DeepEqual(e.mv.scraped, [][]int64{{1}}) {
		t.Fatalf("pins %v scrapes %v", e.mv.pins, e.mv.scraped)
	}
	if m := e.svc.Rescued()[1]; !m.PinnedAt.Equal(t0) || m.Kept {
		t.Fatalf("mark = %+v", m)
	}
	ev := e.events(domain.EvPriorityStarted)
	if len(ev) != 1 || ev[0].PriorityID != v.ID || ev[0].DownloadID != 1 || !ev[0].NoQueue || ev[0].Downloader != "qb" ||
		ev[0].Step != "pinned" {
		t.Fatalf("started = %+v", ev)
	}
	if got := e.rec.Of(domain.EvPriorityStarted)[0]; got.Actor != "chatbot:phone" || got.Kind != domain.KindMovie ||
		len(got.Items) != 1 || !reflect.DeepEqual(got.Items[0], duneItem) {
		t.Fatalf("event = %+v", got)
	}
	p := e.priority(v.ID)
	if !reflect.DeepEqual(p.Tried, []string{"hash1"}) || p.Level != l2160 || !reflect.DeepEqual(p.Links, []domain.ItemRef{dune}) ||
		p.Downloader != "qb" || !p.StartedAt.Equal(t0) {
		t.Fatalf("priority = %+v", p)
	}

	again := e.prioritise(1)
	if again.ID != v.ID || len(e.events(domain.EvPriorityStarted)) != 1 {
		t.Fatal("a second prioritise started again")
	}
}

func TestPrioritiseRefuses(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.svc.Prioritise(ctx, 9, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	d := e.q.add(2, "Usenet.Thing", l1080, dune)
	d.Protocol = domain.ProtoUsenet
	e.q.dls[2] = d
	var ne NotEligibleError
	if _, err := e.svc.Prioritise(ctx, 2, "x"); !errors.As(err, &ne) || ne.Reason != rescue.NotTorrent {
		t.Fatalf("usenet: %v", err)
	}
	e.q.add(3, "Paused.Kind", l1080, dune)
	e.mode = domain.ModeShadow
	if _, err := e.svc.Prioritise(ctx, 3, "x"); !errors.As(err, &ne) || ne.Reason != rescue.NotActive {
		t.Fatalf("kind: %v", err)
	}
	e.mode = domain.ModeActive
	e.q.err = errBoom
	if _, err := e.svc.Prioritise(ctx, 3, "x"); !errors.Is(err, errBoom) {
		t.Fatalf("queue error: %v", err)
	}
	e.q.err = nil
	e.k.unitErr = errBoom
	if _, err := e.svc.Prioritise(ctx, 3, "x"); !errors.Is(err, errBoom) {
		t.Fatalf("unit error: %v", err)
	}
	e.k.unitErr = nil
	if len(e.svc.prios) != 0 || e.jobs.on[Job] {
		t.Fatal("a refusal left a priority")
	}
}

func TestPrioritiseLimit(t *testing.T) {
	e := newEnv(t)
	e.max = 2
	for id := int64(1); id <= 3; id++ {
		e.q.add(id, "T"+itoa(id), l1080, domain.ItemRef{Kind: domain.KindMovie, ID: id})
	}
	e.prioritise(1)
	e.now = e.now.Add(time.Second)
	e.prioritise(2)
	var le LimitError
	if _, err := e.svc.Prioritise(context.Background(), 3, "x"); !errors.As(err, &le) || le.Max != 2 || len(le.Priorities) != 2 ||
		le.Priorities[0].DownloadID != 2 {
		t.Fatalf("limit: %v %+v", err, le)
	}
	if last := e.mv.pins[len(e.mv.pins)-1]; !reflect.DeepEqual(last, []int64{2, 1}) {
		t.Fatalf("pin order = %v, the latest first", last)
	}
}

func TestStopEndsAndTurnsTheWatchOff(t *testing.T) {
	e := newEnv(t)
	e.q.add(1, "Dune", l2160, dune)
	v := e.prioritise(1)
	ok, err := e.svc.Stop(context.Background(), 1, "chatbot:phone") // by download id
	if err != nil || !ok {
		t.Fatalf("stop = %v %v", ok, err)
	}
	if e.jobs.on[Job] || len(e.svc.Rescued()) != 0 {
		t.Fatal("still watched")
	}
	ev := e.events(domain.EvPriorityEnded)
	if len(ev) != 1 || ev[0].Why != WhyStopped || ev[0].PriorityID != v.ID {
		t.Fatalf("ended = %+v", ev)
	}
	if ok, err := e.svc.Stop(context.Background(), v.ID, "x"); ok || err != nil {
		t.Fatalf("stopping again = %v %v", ok, err)
	}
	e.open()
	if len(e.svc.prios) != 0 {
		t.Fatal("the stopped priority came back")
	}
}

func TestQuietWhileSeedersAreThere(t *testing.T) {
	for name, set := range map[string]func(e *env){
		"connected":     func(e *env) { e.running(1, 3, 0) },
		"fresh scrape":  func(e *env) { e.running(1, 0, 0); e.mv.scrape[1] = rotator.Scraped{Seeders: 4, OK: true} },
		"fast download": func(e *env) { e.running(1, 0, 0) },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.q.add(1, "Dune", l2160, dune)
			set(e)
			e.prioritise(1)
			rate := int64(0)
			if name == "fast download" {
				e.mv.seen[1] = rotator.Seen{Found: true, Live: e.mv.seen[1].Live}
				rate = 60 * 100 * 1024 // 100 KiB/s
				s := e.mv.seen[1]
				s.Live.Seeders = 1
				e.mv.seen[1] = s
			}
			e.minutes(19, rate)
			if len(e.k.searches) != 0 || e.priority(1).Step != rescue.StepPinned {
				t.Fatalf("searched %v, step %s", e.k.searches, e.priority(1).Step)
			}
		})
	}
}

func TestNotStarvedBeforeTenMinutes(t *testing.T) {
	e := newEnv(t)
	e.q.add(1, "Dune", l2160, dune)
	e.running(1, 0, 0)
	e.prioritise(1)
	e.minutes(9, 0)
	if len(e.k.searches) != 0 {
		t.Fatalf("searched after 9 minutes: %v", e.k.searches)
	}
	e.minutes(1, 0)
	if len(e.k.searches) != 1 || !e.k.searches[0].fresh {
		t.Fatalf("no fresh search after 10 minutes: %v", e.k.searches)
	}
}

func TestStarvedSwitchesToMoreSeedersAndTheRaceEndsOnImport(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{
		decided("a", 2160, 20), decided("b", 2160, 140), decided("c", 1080, 300),
		decided("d", 2160, 900, tooSmall), decided("e", 2160, 500, domain.Reason{RuleID: "queue.in_queue"}),
	}
	e.k.found[4].Release.InfoHash = "hash1" // the download itself: tried
	e.starve()
	if len(e.k.grabs) != 1 || e.k.grabRels[0] != "b" {
		t.Fatalf("grabbed %v", e.k.grabRels)
	}
	h := e.k.grabs[0]
	if h.Replaces != 1 || h.Downloader != "qb" || !h.Override || !h.Confirm || h.Downgrade != nil {
		t.Fatalf("hint = %+v", h)
	}
	p := e.priority(1) // the priority keeps its id; its download moves
	if p.DownloadID != 2 || p.Step != rescue.StepMoreSeeders || p.Level != l2160 || p.Pending != nil ||
		!reflect.DeepEqual(p.Tried, []string{"hash1", "bhash"}) {
		t.Fatalf("priority = %+v", p)
	}
	if !reflect.DeepEqual(e.mv.bottoms, []int64{1}) {
		t.Fatalf("bottoms = %v", e.mv.bottoms)
	}
	if last := e.mv.pins[len(e.mv.pins)-1]; !reflect.DeepEqual(last, []int64{2}) {
		t.Fatalf("pinned %v", last)
	}
	marks := e.svc.Rescued()
	if !marks[1].Kept || marks[2].PinnedAt.IsZero() || !marks[2].PinnedAt.Equal(t0) {
		t.Fatalf("marks = %+v", marks)
	}
	sw := e.events(domain.EvPrioritySwitched)
	if len(sw) != 1 || sw[0].From.DownloadID != 1 || sw[0].To.DownloadID != 2 || sw[0].To.Seeders != 140 ||
		sw[0].To.Level != "2160p" || sw[0].From.Level != "2160p" || sw[0].Note != "" || sw[0].DownloadID != 2 {
		t.Fatalf("switched = %+v", sw)
	}
	pairs, _ := e.st.Priorities().Pairs(context.Background())
	if len(pairs) != 2 {
		t.Fatalf("pairs = %+v", pairs)
	}

	e.svc.OnEvent(context.Background(), domain.Event{Type: domain.EvImportCompleted,
		Data: domain.ImportOutcome{DownloadID: 2, Items: []domain.ImportItem{{Item: dune, Outcome: "imported"}}}})
	if !reflect.DeepEqual(e.q.superseded, []int64{1}) {
		t.Fatalf("superseded = %v", e.q.superseded)
	}
	if end := e.events(domain.EvPriorityEnded); len(end) != 1 || end[0].Why != WhyImported {
		t.Fatalf("ended = %+v", end)
	}
	if e.jobs.on[Job] || len(e.svc.Rescued()) != 0 {
		t.Fatal("still watched after the import")
	}
	if pairs, _ := e.st.Priorities().Pairs(context.Background()); len(pairs) != 0 {
		t.Fatalf("pairs left = %+v", pairs)
	}
}

func TestTheOldDownloadWinningTheRaceRemovesTheReplacement(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.starve()
	e.svc.OnEvent(context.Background(), domain.Event{Type: domain.EvImportCompleted,
		Data: domain.ImportOutcome{DownloadID: 1, Items: []domain.ImportItem{{Item: dune, Outcome: "upgraded"}}}})
	if !reflect.DeepEqual(e.q.superseded, []int64{2}) {
		t.Fatalf("superseded = %v", e.q.superseded)
	}
	if len(e.svc.prios) != 0 {
		t.Fatal("the priority survived the winning import")
	}
}

func TestRefusedGrabTriesTheNextOnceThenAsks(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("a", 2160, 50), decided("b", 2160, 140), decided("c", 2160, 30),
		decided("l", 1080, 60, qualityQ)}
	e.k.grabErr["b"] = errBoom
	e.k.grabErr["a"] = errBoom
	e.starve()
	if !reflect.DeepEqual(e.k.grabRels, []string{"b", "a"}) {
		t.Fatalf("grabbed %v", e.k.grabRels)
	}
	noted := e.events(domain.EvPriorityNoted)
	if len(noted) != 2 || noted[0].Note != NoteRefused || noted[0].Why != "boom" {
		t.Fatalf("noted = %+v", noted)
	}
	p := e.priority(1)
	if p.Step != rescue.StepAsked || p.Pending != nil || p.DownloadID != 1 {
		t.Fatalf("priority = %+v", p)
	}
	if asked := e.events(domain.EvPriorityAsked); len(asked) != 1 || len(asked[0].Levels) != 1 || asked[0].Levels[0].Level != "1080p" {
		t.Fatalf("asked = %+v", asked)
	}
}

func TestNothingBetterAsksForALowerQuality(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("a", 2160, 0),
		decided("h", 1080, 60, qualityQ), decided("i", 1080, 90, qualityQ), decided("s", 720, 400, qualityQ),
		decided("x", 1080, 999, tooSmall), decided("z", 480, 0, qualityQ),
	}
	e.starve()
	p := e.priority(1)
	if p.Step != rescue.StepAsked || !p.AskedAt.Equal(e.now) {
		t.Fatalf("priority = %+v", p)
	}
	asked := e.events(domain.EvPriorityAsked)
	want := []domain.PriorityRung{{Level: "1080p", Seeders: 90}, {Level: "720p", Seeders: 400}}
	if len(asked) != 1 || !reflect.DeepEqual(asked[0].Levels, want) || asked[0].From.Level != "2160p" || asked[0].From.DownloadID != 1 {
		t.Fatalf("asked = %+v", asked)
	}
	v, _ := e.svc.List(context.Background(), ListRequest{})
	if len(v.Priorities) != 1 || !reflect.DeepEqual(v.Priorities[0].Levels, []Rung{{"1080p", 90}, {"720p", 400}}) {
		t.Fatalf("view = %+v", v.Priorities)
	}

	ans, err := e.svc.Answer(context.Background(), 1, AnswerLevel, "1080p", "chatbot:phone")
	if err != nil || ans.Switched == nil || ans.Switched.To.Level != "1080p" || ans.Switched.To.Seeders != 90 ||
		ans.Switched.From.DownloadID != 1 || ans.Switched.Downgrade == nil {
		t.Fatalf("answer = %+v %v", ans, err)
	}
	h := e.k.grabs[len(e.k.grabs)-1]
	if e.k.grabRels[len(e.k.grabRels)-1] != "i" || h.Downgrade == nil ||
		*h.Downgrade != (domain.Downgrade{From: "2160p", To: "1080p", By: "chatbot:phone"}) || !h.Override || !h.Confirm {
		t.Fatalf("grab %v %+v", e.k.grabRels, h)
	}
	sw := e.events(domain.EvPrioritySwitched)
	if len(sw) != 1 || sw[0].Note != "downgrade" || e.rec.Of(domain.EvPrioritySwitched)[0].Actor != "chatbot:phone" {
		t.Fatalf("switched = %+v", sw)
	}
	if p := e.priority(1); p.Level != l1080 || p.DownloadID != 2 || p.Step != rescue.StepAsked {
		t.Fatalf("priority after = %+v", p)
	}
	if _, err := e.svc.Answer(context.Background(), 1, AnswerLevel, "720p", "x"); err != nil {
		t.Fatalf("asked again: %v", err)
	}
}

func TestAnswerWaitAndOthers(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("h", 1080, 60, qualityQ)}
	e.starve()
	ctx := context.Background()
	if _, err := e.svc.Answer(ctx, 99, AnswerWait, "", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	ans, err := e.svc.Answer(ctx, 1, AnswerWait, "", "x")
	if err != nil || !ans.Priority.Waiting || ans.Switched != nil {
		t.Fatalf("wait = %+v %v", ans, err)
	}
	e.minutes(30, 0)
	if p := e.priority(1); p.Step != rescue.StepAsked || !p.Waiting {
		t.Fatalf("waiting climbed: %+v", p)
	}
	ans, err = e.svc.Answer(ctx, 1, AnswerOthers, "", "x")
	if err != nil || ans.Priority.Step != "listed" || ans.Priority.ListedAt == nil {
		t.Fatalf("others = %+v %v", ans, err)
	}
	if _, err := e.svc.Answer(ctx, 1, AnswerWait, "", "x"); !errors.Is(err, ErrNoQuestion) {
		t.Fatalf("no question: %v", err)
	}
}

func TestAnswerALevelThatIsGoneLists(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("h", 1080, 60, qualityQ)}
	e.starve()
	if _, err := e.svc.Answer(context.Background(), 1, AnswerLevel, "720p", "x"); !errors.Is(err, ErrLevelGone) {
		t.Fatalf("gone: %v", err)
	}
	if p := e.priority(1); p.Step != rescue.StepListed {
		t.Fatalf("step = %s", p.Step)
	}
	if l := e.events(domain.EvPriorityListed); len(l) != 1 || l[0].Why != "no release left at 720p" {
		t.Fatalf("listed = %+v", l)
	}
}

func TestNothingLowerListsAtOnce(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("x", 1080, 50, tooSmall), decided("y", 2160, 0)}
	e.starve()
	p := e.priority(1)
	if p.Step != rescue.StepListed || !p.ListedAt.Equal(e.now) {
		t.Fatalf("priority = %+v", p)
	}
	l := e.events(domain.EvPriorityListed)
	if len(l) != 1 || l[0].Why != "no lower quality found" || l[0].Count != 2 {
		t.Fatalf("listed = %+v", l)
	}
	if len(e.events(domain.EvPriorityAsked)) != 0 {
		t.Fatal("asked with nothing to offer")
	}
}

func TestTheLadderClimbsWhileStarved(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140), decided("h", 1080, 60, qualityQ)}
	e.starve()
	e.running(2, 0, 0)
	e.minutes(11, 0) // the replacement's clock starts at its first reading
	if p := e.priority(1); p.Step != rescue.StepAsked {
		t.Fatalf("the switched download starved: step %s", p.Step)
	}
	e.minutes(10, 0)
	if p := e.priority(1); p.Step != rescue.StepListed {
		t.Fatalf("the question starved: step %s", p.Step)
	}
	e.minutes(10, 0)
	if p := e.priority(1); p.Step != rescue.StepListed || len(e.events(domain.EvPriorityListed)) != 1 {
		t.Fatalf("the list climbed: %+v", p)
	}
	e.now = e.priority(1).ListedAt.Add(rescue.ListExpiry - time.Minute)
	e.minutes(1, 0)
	if end := e.events(domain.EvPriorityEnded); len(end) != 1 || end[0].Why != WhyNoPick {
		t.Fatalf("ended = %+v", end)
	}
}

func TestIdleDownloadIsNotedOnce(t *testing.T) {
	e := newEnv(t)
	e.q.add(1, "Dune", l2160, dune)
	e.mv.seen[1] = rotator.Seen{Found: true, Live: rotation0()}
	e.mv.scrape[1] = rotator.Scraped{Seeders: 7, OK: true}
	e.prioritise(1)
	e.minutes(130, 0)
	n := e.events(domain.EvPriorityNoted)
	if len(n) != 1 || n[0].Note != NoteNotStarted {
		t.Fatalf("noted = %+v", n)
	}
}

func TestSearchBudgetQueuesTheSearch(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.q.add(1, "Dune", l2160, dune)
	e.running(1, 0, 0)
	e.prioritise(1)
	for i := range 6 { // the hour's budget, spent elsewhere
		_ = e.st.Priorities().AddSearch(ctx, rescueSearchAt(e.now.Add(-time.Duration(30-i)*time.Minute), "movie:"+itoa(int64(i+10))))
	}
	e.minutes(10, 0)
	p := e.priority(1)
	if len(e.k.searches) != 0 || p.SearchDue.IsZero() || p.Step != rescue.StepMoreSeeders {
		t.Fatalf("searched %v, priority %+v", e.k.searches, p)
	}
	n := e.events(domain.EvPriorityNoted)
	if len(n) != 1 || n[0].Note != NoteQueued || n[0].RetryAt == nil || !n[0].RetryAt.Equal(p.SearchDue) {
		t.Fatalf("noted = %+v", n)
	}
	e.now = p.SearchDue.Add(-2 * time.Minute)
	e.minutes(1, 0)
	if len(e.k.searches) != 0 {
		t.Fatal("searched before its time")
	}
	e.now = p.SearchDue
	e.minutes(1, 0)
	if len(e.k.searches) != 1 || len(e.k.grabs) != 1 || e.priority(1).SearchDue.IsZero() == false {
		t.Fatalf("the queued search did not run: %v %+v", e.k.searches, e.priority(1))
	}
}

func TestUnreachableIndexersQueueTheSearch(t *testing.T) {
	e := newEnv(t)
	e.k.sum = automation.Summary{Indexers: 2, Failed: 1, TimedOut: 1}
	e.starve()
	p := e.priority(1)
	if !p.SearchDue.Equal(e.now.Add(retryUnreachable)) || p.Step != rescue.StepMoreSeeders || len(e.events(domain.EvPriorityAsked)) != 0 {
		t.Fatalf("priority = %+v", p)
	}
	e.k.sum = automation.Summary{}
	e.k.err = errBoom
	e.now = p.SearchDue.Add(-time.Minute)
	e.minutes(1, 0)
	if !e.priority(1).SearchDue.Equal(e.now.Add(retryUnreachable)) {
		t.Fatal("a failed search was not queued again")
	}
}

func TestUnreachable(t *testing.T) {
	for _, c := range []struct {
		s    automation.Summary
		want bool
	}{
		{automation.Summary{}, false},
		{automation.Summary{Indexers: 3, Failed: 1, Queued: 1}, false},
		{automation.Summary{Indexers: 3, Failed: 1, Queued: 1, Skipped: 1}, true},
		{automation.Summary{Indexers: 1, TimedOut: 1}, true},
	} {
		if got := unreachable(c.s); got != c.want {
			t.Errorf("unreachable(%+v) = %v", c.s, got)
		}
	}
}

func TestRescrapeOnlyStaleAndSilentPublicDownloads(t *testing.T) {
	e := newEnv(t)
	e.q.add(1, "Dune", l2160, dune)
	e.q.add(2, "Other", l2160, domain.ItemRef{Kind: domain.KindMovie, ID: 2})
	e.q.add(3, "Private", l2160, domain.ItemRef{Kind: domain.KindMovie, ID: 3})
	e.running(1, 0, 0)
	e.running(2, 2, 0)
	e.mv.seen[3] = rotator.Seen{Found: true, Private: true, Live: e.mv.seen[1].Live}
	e.mv.scrape[1] = rotator.Scraped{Seeders: 3, OK: true}
	for id := int64(1); id <= 3; id++ {
		e.prioritise(id)
	}
	e.mv.scraped = nil
	e.minutes(30, 0)
	if len(e.mv.scraped) != 0 {
		t.Fatalf("scraped a fresh scrape: %v", e.mv.scraped)
	}
	e.minutes(1, 0)
	if !reflect.DeepEqual(e.mv.scraped, [][]int64{{1}}) {
		t.Fatalf("scraped %v", e.mv.scraped)
	}
	if sc := e.priority(1).Clock.Scrape; sc.Seeders != 3 || !sc.OK || !sc.At.Equal(e.now) {
		t.Fatalf("scrape = %+v", sc)
	}
}

func TestEventsEndPriorities(t *testing.T) {
	ctx := context.Background()
	other := domain.ItemRef{Kind: domain.KindMovie, ID: 2}
	for _, c := range []struct {
		name string
		ev   domain.Event
		why  string
	}{
		{"failed", domain.Event{Type: domain.EvDownloadFailed, Data: domain.DownloadEventData{DownloadID: 1}}, WhyFailed},
		{"removed", domain.Event{Type: domain.EvDownloadRemoved, Data: domain.DownloadEventData{DownloadID: 1}}, WhyRemoved},
		{"item deleted", domain.Event{Type: domain.EvItemDeleted, Items: []domain.EventItem{duneItem}}, WhyRemoved},
		{"unmonitored", domain.Event{Type: domain.EvItemUpdated, Items: []domain.EventItem{duneItem},
			Data: domain.ItemEventData{Changed: []string{"monitored"}}}, WhyUnmonitored},
		{"kind paused", domain.Event{Type: domain.EvMediaKindMode,
			Data: domain.ModeEventData{Kind: domain.KindMovie, To: domain.ModeShadow}}, WhyNotActive},
		{"other download", domain.Event{Type: domain.EvDownloadFailed, Data: domain.DownloadEventData{DownloadID: 7}}, ""},
		{"other item", domain.Event{Type: domain.EvItemDeleted, Items: []domain.EventItem{{Ref: other}}}, ""},
		{"renamed", domain.Event{Type: domain.EvItemUpdated, Items: []domain.EventItem{duneItem},
			Data: domain.ItemEventData{Changed: []string{"title"}}}, ""},
		{"monitored", domain.Event{Type: domain.EvItemUpdated, Items: []domain.EventItem{duneItem},
			Data: domain.ItemEventData{Monitored: true, Changed: []string{"monitored"}}}, ""},
		{"other kind", domain.Event{Type: domain.EvMediaKindMode,
			Data: domain.ModeEventData{Kind: domain.KindTV, To: domain.ModeShadow}}, ""},
		{"kind active", domain.Event{Type: domain.EvMediaKindMode,
			Data: domain.ModeEventData{Kind: domain.KindMovie, To: domain.ModeActive}}, ""},
		{"partial import", domain.Event{Type: domain.EvImportCompleted,
			Data: domain.ImportOutcome{DownloadID: 7, Items: []domain.ImportItem{{Item: dune, Outcome: "rejected"}}}}, ""},
		{"peer import", domain.Event{Type: domain.EvImportCompleted,
			Data: domain.ImportOutcome{DownloadID: 7, Items: []domain.ImportItem{{Item: dune, Outcome: "imported"}}}}, WhyImported},
		{"unrelated", domain.Event{Type: domain.EvGrabSent}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.q.add(1, "Dune", l2160, dune)
			e.prioritise(1)
			e.svc.OnEvent(ctx, c.ev)
			end := e.events(domain.EvPriorityEnded)
			if c.why == "" {
				if len(end) != 0 {
					t.Fatalf("ended: %+v", end)
				}
				return
			}
			if len(end) != 1 || end[0].Why != c.why || e.rec.Of(domain.EvPriorityEnded)[0].Actor != "automation" {
				t.Fatalf("ended = %+v", end)
			}
		})
	}
}

func TestEventsFilter(t *testing.T) {
	for _, ty := range []domain.EventType{domain.EvImportCompleted, domain.EvDownloadFailed, domain.EvDownloadRemoved,
		domain.EvItemDeleted, domain.EvItemUpdated, domain.EvMediaKindMode} {
		if !Events(ty) {
			t.Errorf("%s is not followed", ty)
		}
	}
	if Events(domain.EvGrabSent) || Events(domain.EvPriorityEnded) {
		t.Error("followed an event the rescue ignores")
	}
}

func TestALoserFailingDissolvesTheGroup(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.starve()
	e.svc.OnEvent(context.Background(), domain.Event{Type: domain.EvDownloadFailed, Data: domain.DownloadEventData{DownloadID: 1}})
	if len(e.svc.groups) != 0 || e.svc.Rescued()[1].Kept {
		t.Fatalf("groups = %+v", e.svc.groups)
	}
	if len(e.svc.prios) != 1 || len(e.events(domain.EvPriorityEnded)) != 0 {
		t.Fatal("the loser failing ended the priority")
	}
}

func TestStartResumesAfterARestart(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.starve()
	e.open()
	p := e.priority(1)
	if p.DownloadID != 2 || p.Step != rescue.StepMoreSeeders || len(e.svc.groups) != 2 || !e.jobs.on[Job] {
		t.Fatalf("after restart %+v groups %v", p, e.svc.groups)
	}
	if m := e.svc.Rescued(); !m[1].Kept || m[2].PinnedAt.IsZero() {
		t.Fatalf("marks = %+v", m)
	}
}

func TestStartDropsAnUnreadableRecord(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.st.Priorities().Create(ctx, 5, []byte("{")); err != nil {
		t.Fatal(err)
	}
	e.open()
	if len(e.svc.prios) != 0 || e.jobs.on[Job] {
		t.Fatal("an unreadable record was loaded")
	}
	rows, _ := e.st.Priorities().All(ctx)
	if len(rows) != 0 {
		t.Fatalf("rows = %v", rows)
	}
}

func TestNewFillsDefaults(t *testing.T) {
	s := New(Deps{})
	if New(Deps{Max: func() int { return 0 }}).d.Max() != DefaultMax || New(Deps{Max: func() int { return 5 }}).d.Max() != 5 {
		t.Fatal("an unset limit is the default")
	}
	if s.d.Max() != 3 || s.d.Budget != rescue.DefaultBudget || s.d.Log == nil || s.d.Now().IsZero() {
		t.Fatalf("deps = %+v", s.d)
	}
}

func TestErrorsSayWhatToDo(t *testing.T) {
	at := time.Date(2026, 12, 7, 11, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		err  error
		want string
	}{
		{NotEligibleError{Reason: "usenet"}, "this download cannot be prioritised: usenet"},
		{LimitError{Max: 3}, "3 downloads are prioritised already (the most allowed); stop one first"},
		{BudgetError{RetryAt: at}, "the search limit is reached; try again after 2026-12-07T11:30:00Z"},
		{ConfirmError{Summary: "Too small"}, "this release was set aside (Too small); confirm to grab it anyway"},
		{RefusedError{Reason: "dangerous"}, "this release can never be grabbed: dangerous"},
	} {
		err, want := c.err, c.want
		if err.Error() != want {
			t.Errorf("%T = %q", err, err.Error())
		}
	}
}

func TestTickWithNothingPrioritisedDoesNothing(t *testing.T) {
	e := newEnv(t)
	if err := e.svc.Tick(context.Background()); err != nil || len(e.mv.pins) != 0 {
		t.Fatalf("tick: %v pins %v", err, e.mv.pins)
	}
}

func TestAStepEnteredLaterAsksAnewWithinTheBudget(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.starve()
	e.running(2, 0, 0)
	e.k.found = append(e.k.found, decided("h", 1080, 60, qualityQ))
	e.now = e.now.Add(rescue.DefaultBudget.PerItem)
	e.minutes(11, 0) // the gap re-anchors the clock
	if p := e.priority(1); p.Step != rescue.StepAsked || !p.Searched.Equal(e.now) {
		t.Fatalf("priority = %+v", p)
	}
	if last := e.k.searches[len(e.k.searches)-1]; !last.fresh {
		t.Fatalf("searches = %+v", e.k.searches)
	}
}

func TestAfterTwoSwitchesTheFirstImportRemovesTheOtherTwo(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.starve()
	e.running(2, 0, 0)
	e.k.found = append(e.k.found, decided("h", 1080, 60, qualityQ))
	e.minutes(11, 0) // the replacement's clock starts at its first reading
	if _, err := e.svc.Answer(context.Background(), 1, AnswerLevel, "1080p", "x"); err != nil {
		t.Fatal(err)
	}
	if p := e.priority(1); p.DownloadID != 3 {
		t.Fatalf("priority = %+v", p)
	}
	if m := e.svc.members(1); len(m) != 3 {
		t.Fatalf("group = %v", m)
	}
	e.svc.OnEvent(context.Background(), domain.Event{Type: domain.EvImportCompleted,
		Data: domain.ImportOutcome{DownloadID: 2, Items: []domain.ImportItem{{Item: dune, Outcome: "imported"}}}})
	if !reflect.DeepEqual(e.q.superseded, []int64{1, 3}) || len(e.svc.groups) != 0 || len(e.svc.prios) != 0 {
		t.Fatalf("superseded %v groups %v", e.q.superseded, e.svc.groups)
	}
}

func TestAStoppedPriorityKeepsItsRace(t *testing.T) {
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.starve()
	if ok, err := e.svc.Stop(context.Background(), 1, "x"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if !e.svc.Rescued()[1].Kept || !e.svc.Rescued()[2].Kept {
		t.Fatalf("marks = %+v", e.svc.Rescued())
	}
	e.svc.OnEvent(context.Background(), domain.Event{Type: domain.EvImportCompleted,
		Data: domain.ImportOutcome{DownloadID: 1, Items: []domain.ImportItem{{Item: dune, Outcome: "imported"}}}})
	if !reflect.DeepEqual(e.q.superseded, []int64{2}) {
		t.Fatalf("superseded = %v", e.q.superseded)
	}
}

func TestAPriorityWaitsWhileItsStorageIsAway(t *testing.T) {
	e := newEnv(t)
	gone := true
	e.svc.d.Storage = testkit.TakeAway(&gone, "/movies", domain.KindMovie)
	e.starve()
	if p := e.priority(1); p.Step != rescue.StepPinned || p.Clock.Run != 0 {
		t.Fatalf("%+v", p)
	}
}
