// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/store"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/tvauto"
)

func TestFederationHintedSearchesReachTheKindsAutomation(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), true))
	ctx := context.Background()
	m, _, err := f.a.Movies.Add(ctx, movies.AddRequest{TMDBID: 603})
	if err != nil {
		t.Fatal(err)
	}
	s := fedSearch{f.a}
	movie := federation.Target{Item: m.Ref()}
	wrong := federation.HintedRelease{Release: domain.Release{Title: "Another.Show.S01E01.720p.WEB", Protocol: domain.ProtoTorrent, Size: 1 << 30}}
	for name, call := range map[string]func(context.Context, federation.Target, federation.HintedRelease) (federation.Decision, error){
		"decide": s.DecideHinted, "grab": s.GrabHinted} {
		d, err := call(ctx, movie, wrong)
		if err != nil || d.Accepted || len(d.Reasons) == 0 {
			t.Fatalf("%s: %+v %v", name, d, err)
		}
	}
	if _, err := s.SearchOne(ctx, movie, "nope"); !errors.Is(err, automation.ErrNoIndexer) {
		t.Fatalf("search of an indexer that does not run: %v", err)
	}
	if _, err := s.DecideHinted(ctx, federation.Target{Item: domain.ItemRef{Kind: domain.KindMusic, ID: 999}}, wrong); err == nil {
		t.Fatal("an unknown album must fail")
	}
	if _, err := s.SearchOne(ctx, federation.Target{Item: domain.ItemRef{Kind: domain.KindBook, ID: 1}}, "x"); !errors.Is(err, errNoHintedKind) {
		t.Fatalf("book: %v", err)
	}
}

func TestFederationTVTargetsMapToUnits(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), true))
	s := fedSearch{f.a}
	u, err := s.tvUnit(context.Background(), federation.Target{Item: domain.ItemRef{Kind: domain.KindTV, ID: 7, Variant: domain.VariantSeries}, Season: 2})
	if err != nil || u != (tvauto.Unit{SeriesID: 7, Season: 2}) {
		t.Fatalf("season pack unit %+v %v", u, err)
	}
	if _, err := s.tvUnit(context.Background(), federation.Target{Item: domain.ItemRef{Kind: domain.KindTV, ID: 99}}); err == nil {
		t.Fatal("an unknown episode must fail")
	}
}

func TestDecisionOfMapsRejectionsAndShadowing(t *testing.T) {
	rejected := automation.Decided{Decision: domain.Decision{Reasons: []domain.Reason{{Message: "too small"}}}}
	if d, err := decisionOf(rejected, automation.HintRejected(rejected.Decision)); err != nil || d.Accepted || d.Reasons[0] != "too small" {
		t.Fatalf("rejected: %+v %v", d, err)
	}
	ok := automation.Decided{Decision: domain.Decision{Accepted: true}}
	if d, err := decisionOf(ok, automation.ErrShadowed); err != nil || d.Accepted || len(d.Reasons) != 1 {
		t.Fatalf("shadowed: %+v %v", d, err)
	}
	if d, err := decisionOf(ok, nil); err != nil || !d.Accepted {
		t.Fatalf("accepted: %+v %v", d, err)
	}
	if _, err := decisionOf(ok, errors.New("downloader down")); err == nil {
		t.Fatal("other failures stay errors")
	}
}

func peerKeys(a *App) []domain.ObjectKey {
	var out []domain.ObjectKey
	for _, d := range (plugins{a}).Downloaders() {
		if d.Key == federation.PeerDownloader {
			out = append(out, d.Key)
		}
	}
	return out
}

func TestPeerDownloaderIsOfferedWhileAPeerAllowsFallback(t *testing.T) {
	cfg := federationConfig(t.TempDir(), true)
	cfg.Federation.Transfers.StagingDir = filepath.Join(t.TempDir(), "peer-downloads")
	f := startFedApp(t, cfg)
	if keys := peerKeys(f.a); len(keys) != 0 {
		t.Fatal("offered without a peer that allows fallback")
	}
	f.reconfigure(func(c *config.Config) {
		p := c.Federation.Peers["ee"]
		p.Fallback.Stalled = "automatic"
		c.Federation.Peers["ee"] = p
	})
	if keys := peerKeys(f.a); len(keys) != 1 {
		t.Fatal("not offered while a peer allows fallback")
	}
	dl, _ := f.a.fed.current().Downloader()
	if !slices.Equal(dl.Protocols(), []domain.Protocol{domain.ProtoPeer}) {
		t.Fatalf("protocols %v", dl.Protocols())
	}
	staging := f.cfg.Load().Federation.Transfers.StagingDir
	f.a.fed.afterPoll(context.Background(), []store.StoredDownload{{Download: domain.Download{Protocol: domain.ProtoTorrent,
		SavePath: filepath.Dir(staging)}}})
	if h, ok := f.a.d.Health.Get(federation.StagingRef); !ok || h.Status == domain.HealthOK {
		t.Fatalf("staging inside a save path: %+v %v", h, ok)
	}
	f.reconfigure(func(c *config.Config) { c.Federation.Enabled = false })
	if keys := peerKeys(f.a); len(keys) != 0 {
		t.Fatal("offered while federation is off")
	}
	f.a.fed.afterPoll(context.Background(), nil) // nothing runs
}

func TestPeerFallbackRuleIsRegistered(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), true))
	if !slices.Contains(f.a.Rules.IDs(), federation.RulePeerFallback) {
		t.Fatalf("rules %v", f.a.Rules.IDs())
	}
	if m, _ := f.a.Rules.Mode(federation.RulePeerFallback); m != "live" {
		t.Fatalf("mode %s", m)
	}
}

func TestFederationServesFromTheKindsRootFolders(t *testing.T) {
	root := t.TempDir()
	f := startFedApp(t, federationConfig(root, true))
	if got := f.a.kindRoots(domain.KindMovie); !slices.Equal(got, []string{root}) {
		t.Fatalf("movie roots %v", got)
	}
	if got := f.a.kindRoots(domain.KindMusic); len(got) != 0 {
		t.Fatalf("music roots %v", got)
	}
}
