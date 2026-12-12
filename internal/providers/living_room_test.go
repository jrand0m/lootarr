// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
)

// A living room with a 1080p TV without HDR, an Apple TV 4K (1st gen),
// Plex and a HomePod pair, at most 10 GB per movie: the module's profile
// keeps MKV releases, skips 4K, HDR and AV1, prefers Dolby Digital sound
// over sound Plex converts, and never takes a file over 10 GB.
func TestLivingRoomChainDecisions(t *testing.T) {
	c, _ := golden(t, "living-room")
	p := profileNamed(t, c, "Medium · Living room")
	if got, ok := p.Ceiling("movie"); !ok || got != 10_000_000_000 {
		t.Fatalf("ceiling %d", got)
	}
	accept := func(title string, size int64) {
		t.Helper()
		if d := decideTitle(p, title, size, nil); !d.Accepted {
			t.Errorf("%s: %v", title, reasonIDs(d))
		}
	}
	accept("Quiet.Valley.2019.1080p.WEB-DL.DDP5.1.H.264-GRP.mkv", 7*gb)
	accept("Quiet.Valley.2019.1080p.BluRay.TrueHD.7.1.x264-GRP", 7*gb)
	accept("Quiet.Valley.2019.720p.WEB-DL.AAC2.0.H.264-GRP", 3*gb)
	for _, title := range []string{
		"Quiet.Valley.2019.2160p.WEB-DL.DDP5.1.HDR.H.265-GRP",
		"Quiet.Valley.2019.1080p.WEB-DL.DDP5.1.HDR.H.265-GRP",
		"Quiet.Valley.2019.1080p.WEB-DL.DDP5.1.AV1-GRP",
		"Quiet.Valley.2019.1080p.BluRay.REMUX.DTS-HD.MA.AVC-GRP",
	} {
		if d := decideTitle(p, title, 7*gb, nil); d.Accepted {
			t.Errorf("%s accepted", title)
		}
	}
	big := decideTitle(p, "Quiet.Valley.2019.1080p.BluRay.DDP5.1.x264-GRP", 11_000_000_000, nil)
	if big.Accepted || !slices.Contains(reasonIDs(big), "size.max") {
		t.Fatalf("11 GB: %v", reasonIDs(big))
	}
	dd, _ := p.Score(decide.TitleSubject("Quiet.Valley.2019.1080p.WEB-DL.DDP5.1.Atmos.H.264-GRP"))
	thd, _ := p.Score(decide.TitleSubject("Quiet.Valley.2019.1080p.BluRay.TrueHD.7.1.x264-GRP"))
	if dd <= thd || thd >= p.Spec().CutoffFormatScore || dd < p.Spec().CutoffFormatScore {
		t.Fatalf("Dolby Digital Plus %d over TrueHD %d, cutoff %d", dd, thd, p.Spec().CutoffFormatScore)
	}
	// a 4K file stays until the owner chooses to replace it
	four := decideTitle(p, "Quiet.Valley.2019.1080p.WEB-DL.DDP5.1.H.264-GRP", 7*gb, &decide.CurrentFile{Quality: "webdl-2160p"})
	if four.Accepted || !strings.Contains(strings.Join(reasonIDs(four), ","), "upgrade.not_better") {
		t.Fatalf("4K file: %v", reasonIDs(four))
	}
	chosen := decideTitle(p, "Quiet.Valley.2019.1080p.WEB-DL.DDP5.1.H.264-GRP", 7*gb, &decide.CurrentFile{Quality: "webdl-2160p", Replace: true})
	if !chosen.Accepted {
		t.Fatalf("chosen 4K file: %v", reasonIDs(chosen))
	}
}
