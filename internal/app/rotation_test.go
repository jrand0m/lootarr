package app

import (
	"context"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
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
