// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package music

import (
	"context"
	"fmt"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// videoFormats are medium formats that hold pictures rather than an audio
// programme; their tracks are never part of an album's files.
var videoFormats = map[string]bool{"dvd": true, "dvd-video": true, "dvd-r video": true, "blu-ray": true, "blu-ray-r": true,
	"hd-dvd": true, "hd dvd": true, "vhs": true, "betamax": true, "vcd": true, "svcd": true, "cvd": true,
	"laserdisc": true, "vhd": true, "ced": true, "umd": true}

// videoMedium reports whether a medium format is a video disc or tape.
func videoMedium(format string) bool {
	return videoFormats[strings.ToLower(strings.TrimSpace(format))]
}

// dataTrack reports whether a track title marks the computer data part of
// an enhanced disc.
func dataTrack(title string) bool {
	return strings.EqualFold(strings.TrimSpace(title), "[data track]")
}

// AudioOnly keeps the audio of an edition: video media and data tracks are
// dropped, then media left without tracks. Media keep their positions.
func AudioOnly(r plugin.ReleaseRecord) plugin.ReleaseRecord {
	media := make([]plugin.MediumRecord, 0, len(r.Media))
	for _, m := range r.Media {
		if videoMedium(m.Format) {
			continue
		}
		if m.Tracks = audioTracks(m.Tracks); len(m.Tracks) > 0 {
			media = append(media, m)
		}
	}
	r.Media = media
	return r
}

func audioTracks(tracks []plugin.TrackRecord) []plugin.TrackRecord {
	out := make([]plugin.TrackRecord, 0, len(tracks))
	for _, t := range tracks {
		if !dataTrack(t.Title) {
			out = append(out, t)
		}
	}
	return out
}

// audioEditions reduces every edition to its audio and keeps those with
// tracks left; when none has any, every reduced edition is kept.
func audioEditions(rels []plugin.ReleaseRecord) []plugin.ReleaseRecord {
	all := make([]plugin.ReleaseRecord, len(rels))
	var withAudio []plugin.ReleaseRecord
	for i, r := range rels {
		all[i] = AudioOnly(r)
		if all[i].TrackCount() > 0 {
			withAudio = append(withAudio, all[i])
		}
	}
	if len(withAudio) == 0 {
		return all
	}
	return withAudio
}

// SetEditionLock fixes an album's edition: a non-empty edition id selects
// that edition and locks it, so imports never move the album; "" unlocks
// and keeps the current edition. It publishes item.updated for "edition".
func (s *Service) SetEditionLock(ctx context.Context, albumID int64, editionMBID string) error {
	al, err := s.Album(ctx, albumID)
	if err != nil {
		return err
	}
	tracks, err := s.lockTracks(ctx, &al, editionMBID)
	if err != nil {
		return err
	}
	al.EditionLocked = editionMBID != ""
	if err := s.d.Repo.SetEdition(ctx, al, tracks); err != nil {
		return err
	}
	s.publish(ctx, domain.EvItemUpdated, "user", []domain.EventItem{s.AlbumItem(ctx, albumID)},
		domain.ItemEventData{Monitored: al.Monitored, Changed: []string{"edition"}})
	return nil
}

// lockTracks returns the tracks to store for the edition being locked,
// switching al to that edition when it is not the current one.
func (s *Service) lockTracks(ctx context.Context, al *domain.Album, mbid string) ([]domain.Track, error) {
	if mbid == "" || mbid == al.EditionMBID {
		return s.d.Repo.Tracks(ctx, al.ID)
	}
	md, err := s.metadata()
	if err != nil {
		return nil, err
	}
	rels, err := md.Releases(ctx, al.MBID)
	if err != nil {
		return nil, err
	}
	for _, r := range rels {
		if r.MBID == mbid {
			var tracks []domain.Track
			*al, tracks = Edition(*al, r)
			return tracks, nil
		}
	}
	return nil, fmt.Errorf("edition %s of album %d: %w", mbid, al.ID, ErrNotFound)
}
