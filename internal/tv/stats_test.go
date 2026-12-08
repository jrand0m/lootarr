// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tv

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestEpisodeCountIncludesUnmonitoredEpisodesWithFiles(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	aired := now.Add(-48 * time.Hour)
	eps := []domain.Episode{
		{Season: 1, Number: 1, Monitored: false, FileID: 1, AirAt: &aired},
		{Season: 1, Number: 2, Monitored: false, FileID: 2, AirAt: &aired},
		{Season: 1, Number: 3, Monitored: true, AirAt: &aired},
		{Season: 1, Number: 4, Monitored: false, AirAt: &aired},
		{Season: 0, Number: 1, Monitored: false, FileID: 3, AirAt: &aired},
		{Season: 0, Number: 2, Monitored: true, AirAt: &aired}, // a wanted special without a file is not counted
	}
	files := map[int64]domain.LibraryFile{1: {Size: 10}, 2: {Size: 10}, 3: {Size: 10}}
	st := Build(domain.Series{}, nil, eps, files, now).Series.Stats
	if st.EpisodeFileCount != 3 || st.EpisodeCount != 4 {
		t.Fatalf("files %d of %d, want 3 of 4 (every episode with a file plus the monitored aired one)", st.EpisodeFileCount, st.EpisodeCount)
	}
}
