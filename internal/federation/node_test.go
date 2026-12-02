package federation

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/testkit"
)

var bg = context.Background()

func wallAt(t time.Time) func() time.Time { return func() time.Time { return t } }

func TestFirstEnableStoresNodeIDModeAndJoinStamp(t *testing.T) {
	repo := testkit.Store(t).Federation()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	id, err := openNode(bg, repo, config.Federation{Node: config.FederationNode{ID: "sa"}, Mode: "grow-only"}, wallAt(at))
	if err != nil {
		t.Fatal(err)
	}
	n, ok, err := repo.Node(bg)
	if err != nil || !ok {
		t.Fatalf("node row: %v %v", ok, err)
	}
	if n.NodeID != "sa" || n.Mode != "grow-only" || !n.EnabledAt.Equal(at) {
		t.Fatalf("stored %+v", n)
	}
	join, err := crdt.ParseHLC(n.JoinStamp)
	if err != nil || join.Wall != at.UnixMilli() || join.Node != "sa" {
		t.Fatalf("join stamp %q: %v", n.JoinStamp, err)
	}
	if id.id != "sa" || id.mode != crdt.GrowOnly || id.join != join {
		t.Fatalf("identity %+v", id)
	}
}

func TestReopenKeepsJoinAndFollowsTheConfiguredMode(t *testing.T) {
	repo := testkit.Store(t).Federation()
	t0 := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	first, err := openNode(bg, repo, config.Federation{Node: config.FederationNode{ID: "sa"}, Mode: "observed-remove"}, wallAt(t0))
	if err != nil {
		t.Fatal(err)
	}
	again, err := openNode(bg, repo, config.Federation{Node: config.FederationNode{ID: "sa"}, Mode: "grow-only"}, wallAt(t0.Add(time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	n, _, _ := repo.Node(bg)
	if again.join != first.join || n.Mode != "grow-only" || again.mode != crdt.GrowOnly || !n.EnabledAt.Equal(t0) {
		t.Fatalf("reopened %+v stored %+v", again, n)
	}
}

func TestADifferentNodeIDRefusesToOpen(t *testing.T) {
	repo := testkit.Store(t).Federation()
	now := wallAt(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	if _, err := openNode(bg, repo, config.Federation{Node: config.FederationNode{ID: "sa"}, Mode: "observed-remove"}, now); err != nil {
		t.Fatal(err)
	}
	_, err := openNode(bg, repo, config.Federation{Node: config.FederationNode{ID: "ee"}, Mode: "observed-remove"}, now)
	if !errors.Is(err, ErrNodeChanged) {
		t.Fatalf("want ErrNodeChanged, got %v", err)
	}
	if n, _, _ := repo.Node(bg); n.NodeID != "sa" {
		t.Fatalf("stored id changed to %q", n.NodeID)
	}
}

func TestAnUnknownModeRefusesToOpen(t *testing.T) {
	repo := testkit.Store(t).Federation()
	_, err := openNode(bg, repo, config.Federation{Node: config.FederationNode{ID: "sa"}, Mode: "sometimes"}, wallAt(time.Now()))
	if err == nil {
		t.Fatal("unknown mode accepted")
	}
	if _, ok, _ := repo.Node(bg); ok {
		t.Fatal("node stored for a bad mode")
	}
}

func TestClockStampSurvivesRestartWithWallClockBehind(t *testing.T) {
	repo := testkit.Store(t).Federation()
	cfg := config.Federation{Node: config.FederationNode{ID: "sa"}, Mode: "observed-remove"}
	later := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	id, err := openNode(bg, repo, cfg, wallAt(later))
	if err != nil {
		t.Fatal(err)
	}
	var last crdt.HLC
	for range 3 {
		last = id.clock.Tick()
	}
	if err := id.save(bg, repo); err != nil {
		t.Fatal(err)
	}
	restarted, err := openNode(bg, repo, cfg, wallAt(later.Add(-24*time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	if next := restarted.clock.Tick(); next.Compare(last) <= 0 {
		t.Fatalf("stamp after restart %s not after %s", next, last)
	}
}
