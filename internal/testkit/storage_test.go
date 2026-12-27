// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package testkit

import (
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestTakeAwayTakesAFolderAndItsKinds(t *testing.T) {
	gone := true
	s := TakeAway(&gone, "/tv", domain.KindTV)
	for _, c := range []struct {
		kind domain.MediaKind
		path string
		away bool
	}{{domain.KindTV, "", true}, {domain.KindMovie, "", false}, {"", "/tv", true}, {"", "/tv/a", true}, {"", "/tv-old/a", false}} {
		if got := s.Check(c.kind, c.path); errors.Is(got, domain.ErrStorageAway) != c.away {
			t.Errorf("%q %q: %v", c.kind, c.path, got)
		}
	}
	gone = false
	if err := s.Check(domain.KindTV, "/tv"); err != nil {
		t.Fatal(err)
	}
}
