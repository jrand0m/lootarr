// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest_test

import (
	"bytes"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
)

const (
	passkey  = "0123456789abcdef0123456789abcdef"
	apikey   = "feedfacecafebeef"
	clubGUID = "https://club.example/details.php?id=%d&passkey=" + passkey
	clubURL  = "https://club.example/download.php?id=%d&passkey=" + passkey + "&apikey=" + apikey
)

var (
	club      = federation.IndexerIdentity{Key: "club", Def: "clubdef"}
	tpb       = federation.IndexerIdentity{Key: "tpb", Def: "thepiratebay", Public: true, Trackers: []string{"udp://open.example:1337/announce"}}
	clubOther = federation.IndexerIdentity{Key: "myclub", Def: "clubdef"} // the same tracker under another instance name
)

// release is what an indexer answers for movie n.
func release(n int64, proto domain.Protocol) domain.Release {
	return domain.Release{Title: fmt.Sprintf("Movie.%d.2021.1080p.BluRay.x264-GRP", n), Protocol: proto, Size: 8 << 30,
		InfoHash: fmt.Sprintf("%040x", n), GUID: fmt.Sprintf(clubGUID, n), DownloadURL: fmt.Sprintf(clubURL, n)}
}

// pair is a and b sharing movies; a has imported nothing yet.
func pair(t *testing.T, setup func(a, b *fedtest.Node)) *fedtest.Harness {
	h := fedtest.New(t)
	setup(h.Node("a"), h.Node("b"))
	h.Link("a", "b", domain.KindMovie)
	h.Start()
	return h
}

// addAndImport adds movie tmdb on a, lets it reach b, then imports rel on a
// through indexer and lets the hint wait pass on b.
func addAndImport(t *testing.T, h *fedtest.Harness, tmdb int64, rel domain.Release, indexer domain.ObjectKey) {
	t.Helper()
	a := h.N("a")
	m, _, err := a.Lib.Movies().Add(bg, movies.AddRequest{TMDBID: tmdb})
	if err != nil {
		t.Fatal(err)
	}
	h.Advance(5 * time.Second)
	a.Import(domain.KindMovie, rel, "Bluray-1080p", indexer, m.Ref())
	h.Advance(11 * time.Minute)
}

func hintOutcomes(n *fedtest.Node) []domain.FederationHintData {
	var out []domain.FederationHintData
	for _, ev := range historyOf(n, domain.EvFederationHint) {
		out = append(out, ev.Data.(domain.FederationHintData))
	}
	return out
}

func TestHintSameIndexer(t *testing.T) {
	h := pair(t, func(a, b *fedtest.Node) {
		a.Indexers.Run(club)
		b.Indexers.Run(clubOther)
		rel := release(603, domain.ProtoTorrent)
		other := release(604, domain.ProtoTorrent)
		b.Search.Answer("myclub", other, rel)
	})
	addAndImport(t, h, 603, release(603, domain.ProtoTorrent), "club")
	b := h.N("b")
	got := b.Search.Grabbed()
	if len(got) != 1 || got[0].Hinted.Release.InfoHash != release(603, domain.ProtoTorrent).InfoHash || got[0].Hinted.Payload != nil {
		t.Fatalf("b grabbed %+v", got)
	}
	if s := b.Lib.Searched(); len(s) != 0 {
		t.Fatalf("b also ran a full search: %v", s)
	}
	if o := hintOutcomes(b); len(o) != 1 || o[0].Outcome != "used" || o[0].Peer != "a" {
		t.Fatalf("hint outcomes %+v", o)
	}
}

func TestHintPublicMagnet(t *testing.T) {
	h := pair(t, func(a, b *fedtest.Node) {
		a.Indexers.Run(tpb)
		b.Indexers.Know(tpb.Def, tpb.Trackers...)
	})
	rel := release(603, domain.ProtoTorrent)
	addAndImport(t, h, 603, rel, "tpb")
	got := h.N("b").Search.Grabbed()
	want, _ := crdt.BuildMagnet(rel.InfoHash, rel.Title, tpb.Trackers)
	if len(got) != 1 || got[0].Hinted.Payload == nil || got[0].Hinted.Payload.URL != want {
		t.Fatalf("b grabbed %+v, want magnet %s", got, want)
	}
	if s := h.N("b").Lib.Searched(); len(s) != 0 {
		t.Fatalf("b also ran a full search: %v", s)
	}
}

func TestHintRejectedByProfile(t *testing.T) {
	h := pair(t, func(a, b *fedtest.Node) {
		a.Indexers.Run(club)
		b.Indexers.Run(club)
		b.Search.Answer("club", release(603, domain.ProtoTorrent))
		b.Search.Reject(func(domain.Release) string { return "quality bluray-1080p is not wanted" })
	})
	addAndImport(t, h, 603, release(603, domain.ProtoTorrent), "club")
	b := h.N("b")
	if g := b.Search.Grabbed(); len(g) != 0 {
		t.Fatalf("b grabbed a release its profile rejects: %+v", g)
	}
	if s := b.Lib.Searched(); len(s) != 1 {
		t.Fatalf("b did not search normally: %v", s)
	}
	if o := hintOutcomes(b); len(o) != 1 || o[0].Outcome != "rejected" || o[0].Reason != "quality bluray-1080p is not wanted" {
		t.Fatalf("hint outcomes %+v", o)
	}
}

// secrets are forms of credentials and payloads no hint may carry.
var secrets = regexp.MustCompile(`(?i)` + passkey + `|` + apikey + `|passkey|apikey|api_key|cookie|club\.example|d8:announce|<nzb|<\?xml`)

func TestHintNeverCarriesSecrets(t *testing.T) {
	h := pair(t, func(a, b *fedtest.Node) {
		a.Indexers.Run(club)
		a.Indexers.Run(tpb)
		b.Indexers.Know(tpb.Def, tpb.Trackers...)
	})
	addAndImport(t, h, 603, release(603, domain.ProtoTorrent), "club")
	nzb := release(604, domain.ProtoUsenet)
	nzb.Title = "Movie.604.2021.1080p.WEB-DL"
	addAndImport(t, h, 604, nzb, "club")
	pub := release(605, domain.ProtoTorrent)
	pub.DownloadURL = "magnet:?xt=urn:btih:" + pub.InfoHash + "&tr=https://tracker.example/" + passkey + "/announce"
	addAndImport(t, h, 605, pub, "tpb")
	wire := h.Wire()
	if !bytes.Contains(wire, []byte(`"hints"`)) || !bytes.Contains(wire, []byte(crdt.HashGUID(fmt.Sprintf(clubGUID, 603)))) {
		t.Fatal("no hint travelled; the scan proves nothing")
	}
	if m := secrets.Find(wire); m != nil {
		t.Fatalf("the wire carries %q", m)
	}
}

func TestHintHitRate(t *testing.T) {
	const cases = 20
	h := pair(t, func(a, b *fedtest.Node) {
		a.Indexers.Run(club)
		b.Indexers.Run(clubOther)
		var rels []domain.Release
		for n := int64(1); n <= cases; n++ {
			rels = append(rels, release(1000+n, domain.ProtoTorrent))
		}
		b.Search.Answer("myclub", rels...)
	})
	for n := int64(1); n <= cases; n++ {
		addAndImport(t, h, 1000+n, release(1000+n, domain.ProtoTorrent), "club")
	}
	b := h.N("b")
	hits := len(b.Search.Grabbed())
	full := len(b.Lib.Searched())
	t.Logf("hint hit rate: %d of %d grabbed without a full search (%d full searches)", hits, cases, full)
	if hits*10 < cases*9 || full > cases-hits {
		t.Fatalf("hit rate %d/%d, full searches %d", hits, cases, full)
	}
}
