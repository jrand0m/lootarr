package app

import (
	"context"
	"errors"
	"testing"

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
