// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package music

import (
	"context"
	"fmt"
	"slices"

	"github.com/jrand0m/lootarr/internal/plugin"
)

// AlbumInfo is one release group from the provider with the track count of
// its standard edition.
type AlbumInfo struct {
	plugin.AlbumRecord
	TrackCount int `json:"trackCount"`
}

// AlbumInfo describes a release group of an artist: from the provider's
// release-group lookup when it has one, else from the artist's
// discography; the track count is the standard edition's.
func (s *Service) AlbumInfo(ctx context.Context, artistMBID, albumMBID string) (AlbumInfo, error) {
	md, err := s.metadata()
	if err != nil {
		return AlbumInfo{}, err
	}
	rec, err := releaseGroup(ctx, md, artistMBID, albumMBID)
	if err != nil {
		return AlbumInfo{}, err
	}
	rels, err := md.Releases(ctx, albumMBID)
	return AlbumInfo{AlbumRecord: rec, TrackCount: standardTrackCount(rels)}, err
}

func releaseGroup(ctx context.Context, md plugin.MusicMetadata, artistMBID, albumMBID string) (plugin.AlbumRecord, error) {
	if rg, ok := md.(plugin.ReleaseGroupMetadata); ok {
		return rg.ReleaseGroup(ctx, albumMBID)
	}
	artist, err := md.Artist(ctx, artistMBID)
	if err != nil {
		return plugin.AlbumRecord{}, err
	}
	for _, al := range artist.Albums {
		if al.MBID == albumMBID {
			return al, nil
		}
	}
	return plugin.AlbumRecord{}, fmt.Errorf("no release group %s: %w", albumMBID, plugin.ErrNotFound)
}

// standardTrackCount is the smallest track count of the official editions
// (the standard edition; deluxe ones add tracks), else of any edition; 0
// when there is none (pure).
func standardTrackCount(rels []plugin.ReleaseRecord) int {
	official := slices.DeleteFunc(slices.Clone(rels), func(r plugin.ReleaseRecord) bool { return r.Status != "official" })
	if len(official) == 0 {
		official = rels
	}
	best := 0
	for _, r := range official {
		if n := r.TrackCount(); best == 0 || n < best {
			best = n
		}
	}
	return best
}
