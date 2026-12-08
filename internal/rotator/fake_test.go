// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotator

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"maps"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/scrape"
	"github.com/jrand0m/lootarr/internal/store"
)

var t0 = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

var errBoom = errors.New("boom")

// fakeClient is a download client with a queue.
type fakeClient struct {
	snaps     []plugin.Snapshot
	listErr   error
	moves     []string
	moveErr   error
	announces map[string][]string
	annErr    error
	annCalls  int
	cats      []string
}

func (f *fakeClient) Test(context.Context) error                             { return nil }
func (f *fakeClient) Protocols() []domain.Protocol                           { return []domain.Protocol{domain.ProtoTorrent} }
func (f *fakeClient) Add(context.Context, plugin.AddRequest) (string, error) { return "", nil }
func (f *fakeClient) Remove(context.Context, string, bool) error             { return nil }
func (f *fakeClient) Pause(context.Context, string) error                    { return nil }
func (f *fakeClient) Resume(context.Context, string) error                   { return nil }
func (f *fakeClient) EnsureCategory(context.Context, string, string) error   { return nil }

func (f *fakeClient) List(_ context.Context, cats []string) ([]plugin.Snapshot, error) {
	f.cats = cats
	return f.snaps, f.listErr
}

func (f *fakeClient) SetPriority(_ context.Context, id string, p plugin.Priority) error {
	f.moves = append(f.moves, string(p)+":"+id)
	return f.moveErr
}

// announcing adds the announce capability.
type announcing struct{ *fakeClient }

func (a announcing) Announces(_ context.Context, id string) ([]string, error) {
	a.annCalls++
	return a.announces[id], a.annErr
}

type memStore struct {
	recs            map[int64]rotation.Record
	allErr, saveErr error
	deleted         []int64
}

func (m *memStore) All(context.Context) (map[int64]rotation.Record, error) {
	return maps.Clone(m.recs), m.allErr
}

func (m *memStore) Save(_ context.Context, recs []rotation.Record) error {
	for _, r := range recs {
		m.recs[r.DownloadID] = r
	}
	return m.saveErr
}

func (m *memStore) Delete(_ context.Context, ids []int64) error {
	for _, id := range ids {
		delete(m.recs, id)
		m.deleted = append(m.deleted, id)
	}
	return nil
}

type fakeScraper struct {
	asked  map[string][]string
	counts map[string]scrape.Count
}

func (f *fakeScraper) Counts(_ context.Context, by map[string][]string) map[string]scrape.Count {
	f.asked = by
	return f.counts
}

type fakeFallback struct {
	took      bool
	replacing bool
	offered   []int64
}

func (f *fakeFallback) TakeOver(_ context.Context, d store.StoredDownload, _ automation.StallFinding) bool {
	f.offered = append(f.offered, d.ID)
	return f.took
}

func (f *fakeFallback) Replacing(context.Context, int64) bool { return f.replacing }

type env struct {
	svc      *Service
	client   *fakeClient
	st       *memStore
	sc       *fakeScraper
	fb       *fakeFallback
	list     []store.StoredDownload
	listErr  error
	set      Settings
	now      time.Time
	removed  []int64
	modes    domain.Modes
	noClient bool
	announce bool
	logs     bytes.Buffer
}

func newEnv() *env {
	e := &env{client: &fakeClient{}, st: &memStore{recs: map[int64]rotation.Record{}}, sc: &fakeScraper{},
		set: Settings{Mode: ModeLive, Band: 2, ProbeShare: 0.5}, now: t0, announce: true}
	e.svc = New(Deps{
		Active: func(context.Context) ([]store.StoredDownload, error) { return e.list, e.listErr },
		Downloader: func(domain.ObjectKey) (plugin.Downloader, bool) {
			if e.announce {
				return announcing{e.client}, !e.noClient
			}
			return e.client, !e.noClient
		},
		Store:    e.st,
		Settings: func() Settings { return e.set },
		Modes:    func(k domain.MediaKind) domain.KindMode { return e.modes.Of(k) },
		Scraper:  e.sc,
		Remove: func(_ context.Context, id int64, _ string) error {
			e.removed = append(e.removed, id)
			return nil
		},
		Now: func() time.Time { return e.now },
		Log: slog.New(slog.NewTextHandler(&e.logs, nil)),
	})
	return e
}

func (e *env) withFallback() {
	e.fb = &fakeFallback{}
	e.svc.d.Fallback = func() Fallback { return e.fb }
}

func dl(id int64, hash string) store.StoredDownload {
	return store.StoredDownload{Download: domain.Download{ID: id, DownloadID: hash, Downloader: "qb", Category: "music",
		Protocol: domain.ProtoTorrent, Kind: domain.KindMusic, Title: "t" + hash}}
}

func snap(hash string, pos int, state domain.DownloadState, size, done int64, swarm int) plugin.Snapshot {
	return plugin.Snapshot{DownloadID: hash, QueuePos: pos, State: state, Size: size, Downloaded: done,
		SwarmSeeders: swarm, InfoHashV1: hash40(hash)}
}

func hash40(h string) string {
	out := []byte("0000000000000000000000000000000000000000")
	copy(out, h)
	return string(out)
}
