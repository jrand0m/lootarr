// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
)

func TestFailureHoldCountsFailuresWithinTheWindow(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	at := func(hours ...int) []time.Time {
		var out []time.Time
		for _, h := range hours {
			out = append(out, t0.Add(time.Duration(h)*time.Hour))
		}
		return out
	}
	h := FailureHold{Limit: 3, Window: 24 * time.Hour}
	cases := []struct {
		name  string
		hold  FailureHold
		times []time.Time
		want  bool
	}{
		{"none", h, nil, false},
		{"two", h, at(0, 1), false},
		{"three within the window", h, at(0, 1, 24), true},
		{"three spread out", h, at(0, 13, 26), false},
		{"three in a row later on", h, at(0, 30, 31, 32), true},
		{"limit 0 never holds", FailureHold{Window: time.Hour}, at(0, 0, 0, 0), false},
		{"limit 1", FailureHold{Limit: 1, Window: time.Hour}, at(5), true},
	}
	for _, c := range cases {
		if got := c.hold.Holds(c.times); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// holdEnv is an env whose film has failed n times within the hour.
func holdEnv(t *testing.T, n int) (*env, *health.Registry) {
	e := newEnv(t)
	reg := health.New(nil, nil, nil)
	e.svc.d.Health = reg
	e.svc.d.Hold = func() FailureHold { return FailureHold{Limit: 3, Window: 24 * time.Hour} }
	e.svc.d.Failures = func(_ context.Context, item domain.ItemRef) ([]time.Time, error) {
		if item != film.Ref() {
			return nil, nil
		}
		var out []time.Time
		for i := range n {
			out = append(out, time.Now().Add(time.Duration(i-n)*time.Minute))
		}
		return out, nil
	}
	e.ix.rels = []domain.Release{rel(good, 4e9, 10)}
	return e, reg
}

func failedImport(title string) domain.Event {
	return domain.Event{Type: domain.EvDownloadFailed, Items: []domain.EventItem{film.EventItem()},
		Data: domain.DownloadEventData{Actor: domain.ActorImport, Reason: "payload-unsafe", Release: domain.ReleaseIdentity{Title: title}}}
}

// After the limit of failed downloads the release is still blocklisted, but
// the item is held: no search, and Health says why.
func TestRepeatedFailuresHoldTheItem(t *testing.T) {
	e, reg := holdEnv(t, 3)
	e.svc.OnFailure(ctx, failedImport("bad"))
	e.svc.Wait()
	if ok, _ := e.st.Blocklist().Has(ctx, film.Ref(), domain.ReleaseIdentity{Title: "bad"}); !ok {
		t.Fatal("the release is still blocklisted")
	}
	if e.ix.searches != 0 || !e.svc.Held(ctx, film.Ref()) {
		t.Fatalf("held: searches %d", e.ix.searches)
	}
	h, ok := reg.Get(HoldRef(film.Ref()))
	if !ok || h.Status != domain.HealthActionNeeded || h.LastErrorClass != health.ClassRepeatedFailures || !strings.Contains(h.LastErrorMessage, "3 downloads failed within 24h0m0s") ||
		!strings.Contains(h.LastErrorMessage, "Example Movie") || !strings.Contains(h.LastErrorMessage, "payload-unsafe") || h.FixHint == "" {
		t.Fatalf("health %+v", h)
	}
	// an automatic grab or another kind's event does not release it
	e.svc.ClearHolds(domain.Event{Type: domain.EvGrabSent, Items: []domain.EventItem{film.EventItem()}, Data: domain.GrabEventData{Origin: domain.OriginAutomatic}})
	e.svc.ClearHolds(domain.Event{Type: domain.EvImportBlocked, Items: []domain.EventItem{film.EventItem()}, Data: domain.ImportEventData{}})
	if h, _ := reg.Get(HoldRef(film.Ref())); h.Status != domain.HealthActionNeeded {
		t.Fatalf("still held: %+v", h)
	}
	// a release grabbed by hand clears the note
	e.svc.ClearHolds(domain.Event{Type: domain.EvGrabSent, Items: []domain.EventItem{film.EventItem()}, Data: domain.GrabEventData{Origin: domain.OriginInteractive}})
	if h, _ := reg.Get(HoldRef(film.Ref())); h.Status != domain.HealthOK {
		t.Fatalf("released: %+v", h)
	}
}

func TestFewerFailuresSearchAgain(t *testing.T) {
	e, reg := holdEnv(t, 2)
	e.svc.OnFailure(ctx, failedImport("bad"))
	e.svc.Wait()
	if e.ix.searches != 1 || e.svc.Held(ctx, film.Ref()) {
		t.Fatalf("searched again: %d", e.ix.searches)
	}
	if _, ok := reg.Get(HoldRef(film.Ref())); ok {
		t.Fatal("no Health record")
	}
	// an import that works clears a note, and never creates one
	other := domain.EventItem{Ref: domain.ItemRef{Kind: domain.KindTV, ID: 4}}
	reg.Fail(HoldRef(film.Ref()), health.ClassRepeatedFailures, "held")
	e.svc.ClearHolds(domain.Event{Type: domain.EvImportCompleted, Items: []domain.EventItem{film.EventItem(), other}, Data: domain.ImportEventData{}})
	if h, _ := reg.Get(HoldRef(film.Ref())); h.Status != domain.HealthOK {
		t.Fatalf("cleared: %+v", h)
	}
	if _, ok := reg.Get(HoldRef(other.Ref)); ok {
		t.Fatal("no record for an item that was never held")
	}
}

func TestNoHoldWithoutItsWiring(t *testing.T) {
	e := newEnv(t)
	if e.svc.Held(ctx, film.Ref()) {
		t.Fatal("nothing wired: never held")
	}
	e.svc.ClearHolds(domain.Event{Type: domain.EvImportCompleted, Items: []domain.EventItem{film.EventItem()}, Data: domain.ImportEventData{}})
	e.ix.rels = []domain.Release{rel(good, 4e9, 10)}
	e.svc.OnFailure(ctx, failedImport("bad"))
	e.svc.Wait()
	if e.ix.searches != 1 {
		t.Fatal("searched again")
	}
}

// Partial wiring never holds and never needs Health; a hold names an
// untitled item by its reference, and clearing an already cleared record
// changes nothing.
func TestHoldEdges(t *testing.T) {
	e := newEnv(t)
	e.svc.d.Failures = func(context.Context, domain.ItemRef) ([]time.Time, error) { return []time.Time{time.Now()}, nil }
	if e.svc.Held(ctx, film.Ref()) {
		t.Fatal("no rule: never held")
	}
	e.svc.d.Hold = func() FailureHold { return FailureHold{Limit: 1, Window: time.Hour} }
	untitled := domain.EventItem{Ref: domain.ItemRef{Kind: domain.KindTV, ID: 7}}
	if !e.svc.holds(ctx, untitled, failure{reason: "r"}) {
		t.Fatal("held without Health")
	}
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	reg := health.New(nil, nil, func() time.Time { clock = clock.Add(time.Minute); return clock })
	e.svc.d.Health = reg
	e.svc.holds(ctx, untitled, failure{reason: "r"})
	h, _ := reg.Get(HoldRef(untitled.Ref))
	if !strings.HasPrefix(h.LastErrorMessage, "tv:7: 1 downloads failed within 1h0m0s (last: r)") {
		t.Fatalf("message %q", h.LastErrorMessage)
	}
	sent := func(o domain.SearchOrigin, typ domain.EventType) domain.Event {
		return domain.Event{Type: typ, Items: []domain.EventItem{untitled}, Data: domain.GrabEventData{Origin: o}}
	}
	e.svc.ClearHolds(domain.Event{Type: domain.EvImportCompleted, Items: []domain.EventItem{untitled}, Data: "junk"})
	e.svc.ClearHolds(sent(domain.OriginInteractive, domain.EvGrabFailed))
	if h, _ := reg.Get(HoldRef(untitled.Ref)); h.Status != domain.HealthActionNeeded {
		t.Fatal("a failed grab by hand, or an event it cannot read, clears nothing")
	}
	e.svc.ClearHolds(sent(domain.OriginInteractive, domain.EvGrabSent))
	first, _ := reg.Get(HoldRef(untitled.Ref))
	e.svc.ClearHolds(sent(domain.OriginInteractive, domain.EvGrabSent))
	if again, _ := reg.Get(HoldRef(untitled.Ref)); first.Status != domain.HealthOK || !again.LastOKAt.Equal(*first.LastOKAt) {
		t.Fatalf("cleared once: %+v %+v", first, again)
	}
}

// The failure follow-up searches movies only; a failed episode is searched
// again by the TV module, never as the movie that shares its id.
func TestFailedEpisodeSearchesNoMovie(t *testing.T) {
	e := newEnv(t)
	e.ix.rels = []domain.Release{rel(good, 4e9, 10)}
	episode := domain.EventItem{Ref: domain.ItemRef{Kind: domain.KindTV, ID: film.ID}}
	e.svc.OnFailure(ctx, domain.Event{Type: domain.EvDownloadFailed, Items: []domain.EventItem{episode},
		Data: domain.DownloadEventData{Release: domain.ReleaseIdentity{Title: "ep"}}})
	e.svc.Wait()
	if e.ix.searches != 0 {
		t.Fatalf("searched %d", e.ix.searches)
	}
}
