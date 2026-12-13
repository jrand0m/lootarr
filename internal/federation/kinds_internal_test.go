// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"maps"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
)

func TestShareStateReportsOnlyWhatIsNewSinceItLastLooked(t *testing.T) {
	var st shareState
	movie, tv := sharePair{"ee", domain.KindMovie}, sharePair{"ee", domain.KindTV}
	kinds, pairs := st.update(map[domain.MediaKind]bool{domain.KindMovie: true}, map[sharePair]bool{movie: true})
	if !slices.Equal(kinds, []domain.MediaKind{domain.KindMovie}) || !slices.Equal(pairs, []sharePair{movie}) {
		t.Fatalf("first look: %v %v", kinds, pairs)
	}
	kinds, pairs = st.update(map[domain.MediaKind]bool{domain.KindMovie: true, domain.KindTV: true}, map[sharePair]bool{movie: true, tv: true})
	if !slices.Equal(kinds, []domain.MediaKind{domain.KindTV}) || !slices.Equal(pairs, []sharePair{tv}) {
		t.Fatalf("second look: %v %v", kinds, pairs)
	}
	if kinds, pairs = st.update(map[domain.MediaKind]bool{domain.KindTV: true}, map[sharePair]bool{tv: true}); len(kinds) != 0 || len(pairs) != 0 {
		t.Fatalf("nothing new: %v %v", kinds, pairs)
	}
}

func TestCurrentSharesMarksEverySharedKindAndPair(t *testing.T) {
	cfg := config.Federation{Peers: map[string]config.FederationPeer{
		"ee": {Kinds: []domain.MediaKind{domain.KindMovie, domain.KindTV}}, // no TV library here
		"ff": {Kinds: []domain.MediaKind{domain.KindMovie}},
	}}
	s := &Service{d: Deps{Config: func() config.Federation { return cfg }, Movies: noMovies{}}}
	kinds, pairs := s.currentShares()
	if !maps.Equal(kinds, map[domain.MediaKind]bool{domain.KindMovie: true}) {
		t.Fatalf("kinds %v", kinds)
	}
	want := map[sharePair]bool{{"ee", domain.KindMovie}: true, {"ff", domain.KindMovie}: true}
	if !maps.Equal(pairs, want) {
		t.Fatalf("pairs %v", pairs)
	}
}
