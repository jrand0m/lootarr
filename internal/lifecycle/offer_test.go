// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle_test

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
)

func src(id int64, st domain.DownloadState, grabbedAgo time.Duration, torrent int64, magnet bool) lifecycle.OfferSource {
	return lifecycle.OfferSource{DownloadID: id, State: st, GrabbedAt: now.Add(-grabbedAgo), TorrentID: torrent, HasMagnet: magnet}
}

func TestChooseOffer(t *testing.T) {
	const imp = domain.StateImported
	for _, tc := range []struct {
		name    string
		sources []lifecycle.OfferSource
		live    bool
		want    int64
		ok      bool
	}{
		{"no sources", nil, false, 0, false},
		{"one imported download", []lifecycle.OfferSource{src(1, imp, time.Hour, 101, true)}, false, 101, true},
		{"latest imported wins", []lifecycle.OfferSource{
			src(1, imp, 3*time.Hour, 101, true),
			src(2, imp, time.Hour, 102, true),
			src(3, imp, 2*time.Hour, 103, true),
		}, false, 102, true},
		{"downloads not imported are ignored", []lifecycle.OfferSource{
			src(1, imp, 3*time.Hour, 101, true),
			src(2, domain.StateFailed, time.Hour, 102, true),
			src(3, domain.StateRemoved, time.Minute, 103, true),
		}, false, 101, true},
		{"no imported download", []lifecycle.OfferSource{src(1, domain.StateFailed, time.Hour, 101, true)}, false, 0, false},
		{"same grab time: the higher download id", []lifecycle.OfferSource{
			src(1, imp, time.Hour, 101, true),
			src(2, imp, time.Hour, 102, true),
		}, false, 102, true},
		{"latest has no magnet", []lifecycle.OfferSource{
			src(1, imp, 3*time.Hour, 101, true),
			src(2, imp, time.Hour, 102, false),
		}, false, 0, false},
		{"latest has no torrent record", []lifecycle.OfferSource{
			src(1, imp, 3*time.Hour, 101, true),
			src(2, imp, time.Hour, 0, false),
		}, false, 0, false},
		{"torrent record without magnet flag", []lifecycle.OfferSource{src(1, imp, time.Hour, 0, true)}, false, 0, false},
		{"item has a live download", []lifecycle.OfferSource{src(1, imp, time.Hour, 101, true)}, true, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := lifecycle.ChooseOffer(tc.sources, tc.live)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("ChooseOffer = (%d, %v), want (%d, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}
