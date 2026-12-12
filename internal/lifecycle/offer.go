// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle

import (
	"cmp"
	"slices"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// OfferSource is one download that imported a library file that has gone
// missing, with its torrent record.
type OfferSource struct {
	DownloadID int64
	State      domain.DownloadState
	GrabbedAt  time.Time
	TorrentID  int64 // 0 = no torrent record
	HasMagnet  bool
}

// ChooseOffer picks the archived torrent to offer for re-download: the one
// of the latest-grabbed imported download. There is none when that download
// has no torrent record or no magnet, or when the item already has a live
// download.
func ChooseOffer(sources []OfferSource, itemHasLiveDownload bool) (torrentID int64, ok bool) {
	imported := slices.DeleteFunc(slices.Clone(sources), func(s OfferSource) bool { return s.State != domain.StateImported })
	if itemHasLiveDownload || len(imported) == 0 {
		return 0, false
	}
	latest := slices.MaxFunc(imported, func(a, b OfferSource) int {
		return cmp.Or(a.GrabbedAt.Compare(b.GrabbedAt), cmp.Compare(a.DownloadID, b.DownloadID))
	})
	if latest.TorrentID == 0 || !latest.HasMagnet {
		return 0, false
	}
	return latest.TorrentID, true
}
