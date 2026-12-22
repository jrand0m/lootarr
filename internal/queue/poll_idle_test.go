// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestAUrlAddedByHandIsAnAcceptedOverride(t *testing.T) {
	e := newEnv(t)
	g, err := e.svc.AddURL(ctx, URLRequest{Kind: domain.KindMovie, Items: []domain.EventItem{movie}, URL: "magnet:?xt=urn:btih:ee&dn=Example.2021"})
	if err != nil || !g.Decision.Accepted {
		t.Fatalf("%+v %v", g.Decision, err)
	}
	sent := e.rec.Of(domain.EvGrabSent)
	if len(sent) != 1 || !sent[0].Data.(domain.GrabEventData).Override {
		t.Fatalf("grab.sent does not mark the override: %+v", sent)
	}
}

// pollMoving grabs one download and makes the client report it downloading.
func pollMoving(t *testing.T, e *env, hash string) {
	t.Helper()
	e.grab(t, hash)
	e.dl.set(hash, func(s *plugin.Snapshot) { s.State = domain.StateDownloading })
	if err := e.svc.Poll(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestPollsKeepTheBaseIntervalForTheGraceAfterAMovingPoll(t *testing.T) {
	e := newEnv(t)
	pollMoving(t, e, "f1")
	base := e.jobs.interval
	for range IdleGrace {
		if err := e.svc.Poll(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if e.jobs.interval != base {
		t.Fatalf("polling slowed down after %d idle polls: %v then %v", IdleGrace, base, e.jobs.interval)
	}
	if err := e.svc.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if e.jobs.interval <= base {
		t.Fatalf("polling did not slow down once idle: %v", e.jobs.interval)
	}
}

// failOnce fails the next list of downloads.
type failOnce struct {
	Repo
	fail bool
}

func (r *failOnce) Downloads(ctx context.Context, states ...domain.DownloadState) ([]store.StoredDownload, error) {
	if r.fail {
		r.fail = false
		return nil, errors.New("database busy")
	}
	return r.Repo.Downloads(ctx, states...)
}

func TestAPollThatCannotReadTheDownloadsCountsAsIdle(t *testing.T) {
	e := newEnv(t)
	pollMoving(t, e, "f2")
	repo := &failOnce{Repo: e.svc.d.Repo}
	e.svc.d.Repo = repo
	base := e.jobs.interval
	for range IdleGrace {
		_ = e.svc.Poll(ctx)
	}
	repo.fail = true
	if err := e.svc.Poll(ctx); err == nil {
		t.Fatal("the failure is reported")
	}
	if e.jobs.interval <= base {
		t.Fatalf("a failed poll was counted as activity: %v", e.jobs.interval)
	}
}

// plainDL hides what a client can do beyond the basics.
type plainDL struct{ plugin.Downloader }

func TestAClientThatCannotListFilesStillAdvancesItsDownloads(t *testing.T) {
	e := newEnv(t)
	e.svc.d.Plugins.(*plugins).dls = []Downloader{{Key: "qb", Impl: plainDL{e.dl}}}
	d := e.grab(t, "f3")
	e.dl.set("f3", func(s *plugin.Snapshot) { s.State = domain.StateDownloading })
	if err := e.svc.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	got, _, _ := e.st.Queue().Download(ctx, d.ID)
	if got.State != domain.StateDownloading {
		t.Fatalf("state %s", got.State)
	}
}

// grabAfterRead runs a grab right after the first list of downloads was read,
// so its reader holds an answer from before the grab.
type grabAfterRead struct {
	Repo
	grab func()
	done chan struct{}
	once sync.Once
}

func (r *grabAfterRead) Downloads(ctx context.Context, states ...domain.DownloadState) ([]store.StoredDownload, error) {
	list, err := r.Repo.Downloads(ctx, states...)
	r.once.Do(func() {
		go func() { defer close(r.done); r.grab() }()
		select {
		case <-r.done:
		case <-time.After(200 * time.Millisecond): // the grab waits for the reader
		}
	})
	return list, err
}

func TestAGrabDuringTheCadenceCheckKeepsPollingOn(t *testing.T) {
	e := newEnv(t)
	repo := &grabAfterRead{Repo: e.svc.d.Repo, grab: func() { e.grab(t, "f4") }, done: make(chan struct{})}
	e.svc.d.Repo = repo
	e.svc.Adjust(ctx)
	<-repo.done
	if e.jobs.enabled != nil && !*e.jobs.enabled {
		t.Fatal("polling is off while a grabbed download waits")
	}
}

// Setting the interval puts the next poll off, so an unchanged one is left alone.
func TestAnUnchangedCadenceIsNotSetAgain(t *testing.T) {
	e := newEnv(t)
	e.grab(t, "f5")
	e.svc.Adjust(ctx)
	if e.jobs.interval != SlowPoll {
		t.Fatalf("interval %v", e.jobs.interval)
	}
	e.jobs.interval = 0
	e.svc.Adjust(ctx)
	if e.jobs.interval != 0 {
		t.Fatalf("the same interval was set again: %v", e.jobs.interval)
	}
}
