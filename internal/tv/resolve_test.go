// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tv

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
)

// shifted is a series whose provider counts seasons one higher than the
// scene does from season 9 on.
func shifted() []domain.Episode {
	return []domain.Episode{
		{ID: 1, Season: 9, Number: 10, Title: "Old Season Ten"},
		{ID: 2, Season: 10, Number: 10, Title: "Familyland"},
		{ID: 3, Season: 10, Number: 11, Title: "Episode 11"},
		{ID: 4, Season: 11, Number: 11, Title: "Episode 11"},
		{ID: 5, Season: 10, Number: 12, Title: "Twins"},
		{ID: 6, Season: 11, Number: 12, Title: "Twins"},
		{ID: 7, Season: 9, Number: 12, Title: "Something Else"},
		{ID: 8, Season: 10, Number: 5, Title: "Ice"},
	}
}

func codes(eps []domain.Episode) []string {
	out := []string{}
	for _, e := range eps {
		out = append(out, e.Code())
	}
	return out
}

func TestResolveFollowsTheEpisodeTitleWhenTheNumberPointsAtAnotherEpisode(t *testing.T) {
	cases := []struct {
		release string
		want    []string
	}{
		// the scene numbers it S09E10, the provider S10E10: the title decides
		{"American.Dad.S09E10.Familyland.1080p.WEB-DL.DDP5.1.H.264-NTb", []string{"S10E10"}},
		// the number names no library episode at all
		{"American.Dad.S08E10.Familyland.1080p.WEB-DL-NTb", []string{"S10E10"}},
		// number and title agree
		{"American.Dad.S10E10.Familyland.1080p.WEB-DL-NTb", []string{"S10E10"}},
		{"American Dad - 10x10 - Familyland [720p]", []string{"S10E10"}},
		// no title, an unknown title or a placeholder title: the number decides
		{"American.Dad.S09E10.1080p.WEB-DL-NTb", []string{"S09E10"}},
		{"American.Dad.S09E10.Nobody.Knows.1080p.WEB-DL-NTb", []string{"S09E10"}},
		{"American.Dad.S10E11.Episode.11.1080p.WEB-DL-NTb", []string{"S10E11"}},
		// a short title still counts
		{"American.Dad.S09E05.Ice.1080p.WEB-DL-NTb", []string{"S10E05"}},
		// a placeholder title never moves a release, even when other episodes carry it
		{"American.Dad.S09E12.Episode.11.1080p.WEB-DL-NTb", []string{"S09E12"}},
		// the numbered episode carries the title, others too: the number decides
		{"American.Dad.S10E12.Twins.1080p.WEB-DL-NTb", []string{"S10E12"}},
		// two other episodes carry the title: never guess
		{"American.Dad.S09E12.Twins.1080p.WEB-DL-NTb", []string{}},
		// packs and multi-episode releases go by number
		{"American.Dad.S09E10E11.Familyland.1080p.WEB-DL-NTb", []string{"S09E10"}},
		{"American.Dad.S10.1080p.WEB-DL-NTb", []string{"S10E10", "S10E11", "S10E12", "S10E05"}},
	}
	for _, tc := range cases {
		got := codes(Resolve(parse.ParseRelease(tc.release), shifted()))
		if len(got) != len(tc.want) || len(got) > 0 && got[0] != tc.want[0] {
			t.Errorf("%s: %v, want %v", tc.release, got, tc.want)
		}
	}
}
