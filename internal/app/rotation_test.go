// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/rotator"
	"github.com/jrand0m/lootarr/internal/rules"
)

func TestRotationIsWired(t *testing.T) {
	cfg := federationConfig(t.TempDir(), false)
	cfg.Rotation = config.Rotation{Mode: "dry-run", Band: 7, ProbeShare: 0.2}
	cfg.RuleModes = map[string]string{rotator.RuleDeadRelease: "live"}
	f := startFedApp(t, cfg)
	var names []string
	for _, j := range f.jobs.List() {
		names = append(names, j.Name)
	}
	for _, want := range []string{rotator.TickJob, rotator.ScrapeJob, rotator.DeadJob} {
		if !slices.Contains(names, want) {
			t.Errorf("job %s not registered: %v", want, names)
		}
	}
	if m, err := f.a.Rules.Mode(rotator.RuleDeadRelease); err != nil || m != rules.ModeLive {
		t.Fatalf("rule mode from config: %v %v", m, err)
	}
	if got := f.a.rotationSettings(); got != (rotator.Settings{Mode: "dry-run", Band: 7, ProbeShare: 0.2}) {
		t.Fatalf("%+v", got)
	}
	if _, ok := f.a.downloaderOf("nope"); ok {
		t.Fatal("unknown downloader")
	}
	if d, ok := f.a.downloaderOf("a"); !ok || d == nil {
		t.Fatal("the configured downloader")
	}
	if f.a.peerFallback() != nil {
		t.Fatal("federation off: no fallback")
	}
	ctx := context.Background()
	if err := f.a.giveUp(ctx, 424242, "x"); err == nil {
		t.Fatal("unknown download")
	}
	for _, j := range f.a.rotationJobs() {
		if err := j.Run(ctx); err != nil {
			t.Errorf("%s: %v", j.Name, err)
		}
	}
}

func TestPeerFallbackFollowsFederation(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), true))
	if f.a.peerFallback() == nil {
		t.Fatal("federation on: fallback offered")
	}
}

func TestGiveUpRemovesBlocklistsAndSearchesAgain(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	ctx := context.Background()
	rec := f.bus.Subscribe(16, func(et domain.EventType) bool { return et == domain.EvDownloadRemoved })
	defer rec.Close()
	ref := domain.ItemRef{Kind: domain.KindMovie, ID: 1}
	_, d, err := f.a.d.Store.Queue().CreateGrab(ctx, domain.Grab{Kind: domain.KindMovie, ItemRefs: []domain.ItemRef{ref}, Downloader: "a", DownloadID: "h"},
		domain.Download{Downloader: "a", DownloadID: "h", Kind: domain.KindMovie, State: domain.StateStalled, Protocol: domain.ProtoTorrent,
			AddedAt: time.Now(), Links: []domain.DownloadLink{{Item: ref, Status: domain.LinkPending}}})
	if err != nil {
		t.Fatal(err)
	}
	// the poller runs on its own; a just-added download the client does not
	// list yet is not taken as removed in the client
	_ = f.a.Queue.Poll(ctx)
	if err := f.a.giveUp(ctx, d.ID, "no seeders"); err != nil {
		t.Fatal(err)
	}
	wait, cancel := context.WithTimeout(ctx, 30*time.Second) // only a bound for a failing test
	defer cancel()
	ev, err := rec.Next(wait)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := ev.Data.(domain.DownloadEventData)
	if !data.FilesDeleted || !data.Blocklist || !data.Research || data.Cause != automation.CauseDeadRelease || data.Reason != "no seeders" {
		t.Fatalf("%+v", data)
	}
}

func TestDownplayIsWired(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	for _, p := range []string{"GET /api/v1/queue/order", "POST /api/v1/queue/downplay"} {
		m, path, _ := strings.Cut(p, " ")
		req, _ := http.NewRequest(m, f.srv.URL+path, nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
	if f.a.MCP == nil || f.a.Rotator == nil {
		t.Fatal("services")
	}
	// a user move reaches the rotator: the download's mark is dropped
	ctx := context.Background()
	st := f.a.d.Store.Rotation()
	if err := st.Save(ctx, []rotation.Record{{DownloadID: 5, Phase: rotation.Waiting, DownplayedAt: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	f.a.unmark(ctx, 5)
	if recs, _ := st.All(ctx); !recs[5].DownplayedAt.IsZero() {
		t.Fatalf("%+v", recs[5])
	}
}
