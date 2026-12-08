// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package parse

import (
	"reflect"
	"testing"
)

func TestParseRelease_EmptyAndJunkStayUnknown(t *testing.T) {
	for _, in := range []string{"", "   ", "-", "[]", "...."} {
		p := ParseRelease(in)
		if p.Resolution.Known || p.Source.Known || p.Codec.Known || p.Year.Known || p.Group.Known {
			t.Errorf("%q: nothing should be known, got %+v", in, p)
		}
		if p.Episode.Kind != EpisodeNone {
			t.Errorf("%q: unexpected episode %+v", in, p.Episode)
		}
	}
}

func TestParseRelease_KeepsRaw(t *testing.T) {
	in := "Some.Movie.2020.1080p.WEB.H264-GRP"
	if got := ParseRelease(in).Raw; got != in {
		t.Fatalf("Raw = %q", got)
	}
}

func TestRevision(t *testing.T) {
	cases := []struct {
		title string
		want  int
	}{
		{"Movie.2020.1080p.WEB.H264-GRP", 1},
		{"Movie.2020.PROPER.1080p.WEB.H264-GRP", 2},
		{"Movie.2020.REPACK.1080p.WEB.H264-GRP", 2},
		{"Show.S01E01v2.1080p.WEB.H264-GRP", 2},
		{"Show.S01E01v3.REPACK.1080p.WEB.H264-GRP", 4},
	}
	for _, c := range cases {
		if got := ParseRelease(c.title).Revision(); got != c.want {
			t.Errorf("%s: Revision = %d, want %d", c.title, got, c.want)
		}
	}
}

func TestEpisodes(t *testing.T) {
	cases := []struct {
		title string
		want  Episode
	}{
		{"Show.S01E03-E01.720p.WEB.H264-GRP", Episode{Kind: EpisodeStandard, Seasons: []int{1}, Episodes: []int{3}}},
		{"Show.S02E01E01.720p.WEB.H264-GRP", Episode{Kind: EpisodeStandard, Seasons: []int{2}, Episodes: []int{1}}},
		{"Show.1x01x02.HDTV.x264-GRP", Episode{Kind: EpisodeStandard, Seasons: []int{1}, Episodes: []int{1, 2}}},
		{"Show.S03-S01.1080p.WEB.H264-GRP", Episode{Kind: EpisodeSeason, Seasons: []int{3}}},
		{"Show.S01E011234.WEB-GRP", Episode{}},
		{"Show.S01E01E0234.WEB-GRP", Episode{Kind: EpisodeStandard, Seasons: []int{1}, Episodes: []int{1}}},
		{"Show.S01E01-720p.WEB-GRP", Episode{Kind: EpisodeStandard, Seasons: []int{1}, Episodes: []int{1}}},
		{"Show.S01E01-E03.720p.WEB-GRP", Episode{Kind: EpisodeStandard, Seasons: []int{1}, Episodes: []int{1, 2, 3}}},
		{"Show.S12/S13.1080p.WEB.H264-GRP", Episode{Kind: EpisodeSeason, Seasons: []int{12, 13}}},
		{"Show S12 & S13 720p HDTV x264-GRP", Episode{Kind: EpisodeSeason, Seasons: []int{12, 13}}},
		{"Show S12+S13 720p HDTV x264-GRP", Episode{Kind: EpisodeSeason, Seasons: []int{12, 13}}},
		{"Show Season 12/13 Complete S12/S13 mixed 720p", Episode{Kind: EpisodeSeason, Seasons: []int{12, 13}}},
		{"Show.Season.3.&.4.1080p.WEB.H264-GRP", Episode{Kind: EpisodeSeason, Seasons: []int{3, 4}}},
		{"Show.Season.4/3.1080p.WEB.H264-GRP", Episode{Kind: EpisodeSeason, Seasons: []int{4, 3}}},
		{"Show.S04/S04.1080p.WEB.H264-GRP", Episode{Kind: EpisodeSeason, Seasons: []int{4}}},
		{"Show.Season.2/.1080p.WEB.H264-GRP", Episode{Kind: EpisodeSeason, Seasons: []int{2}}},
	}
	for _, c := range cases {
		if got := ParseRelease(c.title).Episode; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.title, got, c.want)
		}
	}
}

func TestDashSuffixThatIsAToken_IsNotAGroup(t *testing.T) {
	for _, in := range []string{"Movie.2020.1080p.WEB-DL", "Movie.2020.1080p.BluRay.DTS-HD", "Movie.2020.Part-2"} {
		if g := ParseRelease(in).Group; g.Known {
			t.Errorf("%s: group should be unknown, got %q", in, g.Value)
		}
	}
}

func TestEpisodeTitleIsTheTextBetweenTheNumberAndTheQualityTags(t *testing.T) {
	cases := map[string]string{
		"American.Dad.S09E10.Familyland.1080p.WEB-DL.DDP5.1.H.264-NTb":           "Familyland",
		"Glass.Coast.S02E10.Pilot.Episode.1080p.AMZN.WEB-DL.DDP5.1.H.264-NTb":    "Pilot Episode",
		"Glass.Coast.S02E10.The.Long.Night.REPACK.720p.HDTV.x264-GRP":            "The Long Night",
		"Glass Coast - 2x10 - The Long Night [720p]":                             "The Long Night",
		"Glass.Coast.S02E10.The.Long.Night.mkv":                                  "The Long Night",
		"Glass.Coast.S02E10.1080p.WEB.h264-GRP":                                  "",
		"Glass.Coast.S02E10.WEB.h264-GRP":                                        "",
		"Glass.Coast.S02E10-GRP":                                                 "",
		"Glass.Coast.S02.1080p.WEB.h264-GRP":                                     "",
		"Glass.Coast.2019.03.14.Guest.Name.720p.WEB.h264-GRP":                    "",
		"Glass.Coast.S02E10E11.The.Long.Night.Part.One.and.Two.720p.HDTV.x264-G": "The Long Night Part One and Two",
	}
	for title, want := range cases {
		if got := ParseRelease(title).EpisodeTitle; got != want {
			t.Errorf("%s: %q, want %q", title, got, want)
		}
	}
}

func TestLeadingGroupOfAnUnmarkedTitleIsKept(t *testing.T) {
	if p := ParseRelease("[SubGroup] Some Show"); p.Group.Value != "SubGroup" || p.Title != "Some Show" {
		t.Fatalf("%+v", p)
	}
}
