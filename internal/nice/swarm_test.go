// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/scrape"
)

type fakeScraper struct {
	asked    map[string][]string
	deadline bool
	counts   map[string]scrape.Count
}

func (f *fakeScraper) Counts(ctx context.Context, byTracker map[string][]string) map[string]scrape.Count {
	f.asked = byTracker
	d, ok := ctx.Deadline()
	f.deadline = ok && time.Until(d) <= SwarmTimeout
	return f.counts
}

const (
	hashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hashB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func TestSwarmRefresh(t *testing.T) {
	rels := []domain.Release{
		{ID: "a", Protocol: domain.ProtoTorrent, InfoHash: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", Seeders: 1, Peers: 1,
			DownloadURL: "magnet:?xt=urn:btih:" + hashA + "&tr=udp%3A%2F%2Fone.test%3A1337&tr=http%3A%2F%2Ftwo.test%2Fannounce"},
		{ID: "b", Protocol: domain.ProtoTorrent, Seeders: 2, DownloadURL: "magnet:?xt=urn:btih:" + hashB},
		{ID: "c", Protocol: domain.ProtoTorrent, Seeders: 3, DownloadURL: "https://site.test/c.torrent"},
		{ID: "d", Protocol: domain.ProtoUsenet, InfoHash: hashA, Seeders: 4},
		{ID: "e", Protocol: domain.ProtoTorrent, InfoHash: "not-a-hash", Seeders: 5},
		{ID: "f", Protocol: domain.ProtoTorrent, InfoHash: hashA[:38], Seeders: 6},
	}
	f := &fakeScraper{counts: map[string]scrape.Count{hashA: {Seeders: 40, Leechers: 2}}}
	got, changed := SwarmRefresh(f, []string{"udp://own.test:80"})(context.Background(), rels)
	want := map[string][]string{"udp://one.test:1337": {hashA}, "http://two.test/announce": {hashA}, "udp://own.test:80": {hashA, hashB}}
	if !maps.EqualFunc(f.asked, want, slices.Equal[[]string]) || !f.deadline {
		t.Errorf("asked %v (deadline %v)", f.asked, f.deadline)
	}
	if !changed || got[0].Seeders != 40 || got[0].Peers != 42 || !got[0].SwarmReported || got[1].Seeders != 2 || got[3].Seeders != 4 {
		t.Errorf("applied %+v", got)
	}
	if rels[0].Seeders != 1 {
		t.Error("the stored answer was changed in place")
	}
}

func TestSwarmRefreshWithoutTrackersOrAnswers(t *testing.T) {
	rels := []domain.Release{{ID: "b", Protocol: domain.ProtoTorrent, DownloadURL: "magnet:?xt=urn:btih:" + hashB, Seeders: 2}}
	f := &fakeScraper{}
	if got, changed := SwarmRefresh(f, nil)(context.Background(), rels); changed || f.asked != nil || got[0].Seeders != 2 {
		t.Errorf("nothing to ask: %v %v", changed, f.asked)
	}
	if _, changed := SwarmRefresh(f, []string{"udp://own.test:80"})(context.Background(), rels); changed || len(f.asked) != 1 {
		t.Errorf("no tracker answered: %v %v", changed, f.asked)
	}
}
