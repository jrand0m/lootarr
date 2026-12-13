// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestTheFirstOfferIsAnnounced(t *testing.T) {
	e := newEnv(t)
	_, f := e.imported(domain.StateRemoved)
	e.missing(f.Path, "missing", movie7)
	if n := len(e.rec.Of(domain.EvRedownloadOffered)); n != 1 {
		t.Fatalf("offered events: %d", n)
	}
}

func TestAnImportOfAnUnknownDownloadIsNoSource(t *testing.T) {
	e := newEnv(t)
	f := e.libraryFile("M/m.mkv", content(100), 404, "M/m.mkv")
	if got := e.svc.offerSources(e.ctx, f.Path); len(got) != 0 {
		t.Fatalf("sources %+v", got)
	}
}
