// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescue

import (
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
)

// Level is a quality level the owner reads: the resolution tier for video
// (2160p, 1080p, 720p, SD), the audio quality for music. A higher rank is
// better.
type Level struct {
	Name string `json:"name"`
	Rank int    `json:"rank"`
}

var videoTiers = []struct {
	min  int
	name string
}{{2160, "2160p"}, {1080, "1080p"}, {720, "720p"}, {1, "SD"}}

// LevelOf is the level of a decided release for a kind.
func LevelOf(kind domain.MediaKind, d domain.Decision) Level {
	if kind == domain.KindMusic {
		return audioLevel(d.Quality)
	}
	for i, t := range videoTiers {
		if d.Resolution >= t.min {
			return Level{Name: t.name, Rank: len(videoTiers) - i}
		}
	}
	return Level{Name: "unknown"}
}

func audioLevel(name string) Level {
	for _, q := range decide.AudioLadder() {
		if q.Name == name && q.ID != decide.AudioUnknown {
			return Level{Name: name, Rank: q.Rank}
		}
	}
	return Level{Name: "unknown"}
}
