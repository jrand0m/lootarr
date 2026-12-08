// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
)

// interrupted leaves priority 1 with a grab of release b saved but not
// resolved, as a crash between saving and sending would, then restarts.
func interrupted(t *testing.T, before func(e *env)) *env {
	t.Helper()
	e := newEnv(t)
	e.k.found = []automation.Decided{decided("b", 2160, 140)}
	e.q.add(1, "Dune.Part.Two.2160p.old", l2160, dune)
	e.running(1, 0, 0)
	e.prioritise(1)
	e.svc.mu.Lock()
	p := e.svc.prios[1]
	p.Step = rescue.StepMoreSeeders
	p.Pending = &rescue.Pending{ReleaseID: "b", Title: "Dune.Part.Two.b", InfoHash: "BHASH", At: e.now}
	if err := e.svc.save(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	e.svc.mu.Unlock()
	e.now = e.now.Add(5 * time.Minute)
	if before != nil {
		before(e)
	}
	e.open()
	return e
}

func TestRestartAdoptsTheGrabThatReachedTheQueue(t *testing.T) {
	for name, set := range map[string]func(d *domain.Download){
		"by title": func(d *domain.Download) { d.DownloadID = "other" },
		"by hash":  func(d *domain.Download) { d.Title = "Renamed" },
	} {
		t.Run(name, func(t *testing.T) {
			e := interrupted(t, func(e *env) {
				d := e.q.add(2, "Dune.Part.Two.b", l2160, dune)
				d.DownloadID, d.AddedAt = "bhash", t0.Add(-time.Second)
				set(&d.Download)
				e.q.dls[2] = d
			})
			if len(e.k.grabs) != 0 {
				t.Fatalf("grabbed again: %v", e.k.grabRels)
			}
			p := e.priority(1)
			if p.DownloadID != 2 || p.Pending != nil || p.Level != l2160 {
				t.Fatalf("priority = %+v", p)
			}
			if sw := e.events(domain.EvPrioritySwitched); len(sw) != 1 || sw[0].From.DownloadID != 1 {
				t.Fatalf("switched = %+v", sw)
			}
			if !e.svc.Rescued()[1].Kept {
				t.Fatal("the old download left the race")
			}
		})
	}
}

func TestRestartIgnoresAnOlderDownloadOfTheSameRelease(t *testing.T) {
	e := interrupted(t, func(e *env) {
		d := e.q.add(2, "Dune.Part.Two.b", l2160, dune)
		d.AddedAt = t0.Add(-3 * time.Second)
		e.q.dls[2] = d
	})
	if len(e.k.grabs) != 1 || e.priority(1).DownloadID != 3 {
		t.Fatalf("grabs %v, priority %+v", e.k.grabRels, e.priority(1))
	}
}

func TestRestartRecordsWhatTheClientHolds(t *testing.T) {
	e := interrupted(t, func(e *env) { e.mv.holds["bhash"] = "client-b" })
	if len(e.k.grabs) != 1 || e.k.grabs[0].Held != "client-b" || e.k.grabs[0].Replaces != 1 || !reflect.DeepEqual(e.mv.holdCats, [][]string{{"movies"}}) {
		t.Fatalf("grabs = %+v", e.k.grabs)
	}
	if p := e.priority(1); p.DownloadID != 2 || p.Pending != nil {
		t.Fatalf("priority = %+v", p)
	}
}

func TestRestartSendsAnUnsentGrabOnce(t *testing.T) {
	e := interrupted(t, nil)
	if !reflect.DeepEqual(e.k.grabRels, []string{"b"}) || e.k.grabs[0].Held != "" || !e.k.grabs[0].Override || !e.k.grabs[0].Confirm {
		t.Fatalf("grabs = %+v", e.k.grabs)
	}
	e.open()
	if len(e.k.grabs) != 1 {
		t.Fatal("a second restart sent it again")
	}
}

func TestRestartDropsAGrabWhoseReleaseIsGone(t *testing.T) {
	e := interrupted(t, func(e *env) { e.k.found = nil })
	if len(e.k.grabs) != 0 {
		t.Fatalf("grabbed %v", e.k.grabRels)
	}
	if p := e.priority(1); p.Pending != nil || p.DownloadID != 1 {
		t.Fatalf("priority = %+v", p)
	}
	e.open()
	if e.priority(1).Pending != nil {
		t.Fatal("the dropped grab was not saved")
	}
}
