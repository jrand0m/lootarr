// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

// hintSearcher is a Searcher whose indexers answer scripted releases and
// whose decisions reject the titles it is told to.
type hintSearcher struct {
	mu       sync.Mutex
	releases map[domain.ObjectKey][]domain.Release
	reject   map[string]string // title → reason
	asked    []domain.ObjectKey
	grabbed  []federation.HintedRelease
	targets  []federation.Target
	searched []domain.ItemRef
}

func newHintSearcher() *hintSearcher {
	return &hintSearcher{releases: map[domain.ObjectKey][]domain.Release{}, reject: map[string]string{}}
}

func (f *hintSearcher) Search(_ context.Context, ref domain.ItemRef) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searched = append(f.searched, ref)
	return nil
}

func (f *hintSearcher) SearchOne(_ context.Context, _ federation.Target, ix domain.ObjectKey) ([]domain.Release, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, ix)
	return f.releases[ix], nil
}

func (f *hintSearcher) decide(h federation.HintedRelease) federation.Decision {
	if r, ok := f.reject[h.Release.Title]; ok {
		return federation.Decision{Reasons: []string{r}}
	}
	return federation.Decision{Accepted: true}
}

func (f *hintSearcher) GrabHinted(_ context.Context, t federation.Target, h federation.HintedRelease) (federation.Decision, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := f.decide(h)
	if d.Accepted {
		f.grabbed = append(f.grabbed, h)
		f.targets = append(f.targets, t)
	}
	return d, nil
}

func (f *hintSearcher) DecideHinted(_ context.Context, _ federation.Target, h federation.HintedRelease) (federation.Decision, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.decide(h), nil
}

func (f *hintSearcher) snapshot() (asked []domain.ObjectKey, grabbed []federation.HintedRelease, searched []domain.ItemRef) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked), slices.Clone(f.grabbed), slices.Clone(f.searched)
}

const movieKey = "movie:tmdb:603"

type useNode struct {
	*hintNode
	f *hintSearcher
}

// newUseNode is a receiver running the club indexer only; the public
// tracker's trackers are known from its definition.
func newUseNode(t *testing.T) *useNode {
	t.Helper()
	u := &useNode{hintNode: &hintNode{node: newNode(t, nil)}, f: newHintSearcher()}
	u.deps = func(d *federation.Deps) { d.Indexers, d.Search = clubOnly{}, u.f }
	u.start()
	u.clock.Advance(time.Second) // peers' changes come after this node joined
	return u
}

type clubOnly struct{}

func (clubOnly) Identities() []federation.IndexerIdentity {
	return []federation.IndexerIdentity{{Key: "club", Def: "clubdef"}}
}

func (clubOnly) Trackers(def string) []string {
	if def == "thepiratebay" {
		return publicTrackers
	}
	return nil
}

// wanted replicates the movie from ee; its first search is due after the
// hint wait.
func (u *useNode) wanted() {
	u.t.Helper()
	u.receive(u.from("ee").Add(key2(u.t, movieKey)))
}

func (u *useNode) hinted(h crdt.Hint) {
	u.t.Helper()
	d, err := u.from("ee").PutHint(key2(u.t, movieKey), "", h, clubOnly{}.Trackers)
	if err != nil {
		u.t.Fatal(err)
	}
	u.receive(d)
}

func (u *useNode) waitOut() {
	u.clock.Advance(10 * time.Minute)
	u.s.Settle()
}

func (u *useNode) hintEvents() []domain.FederationHintData {
	var out []domain.FederationHintData
	for _, ev := range u.events.All() {
		if d, ok := ev.Data.(domain.FederationHintData); ok && ev.Type == domain.EvFederationHint {
			out = append(out, d)
		}
	}
	return out
}

func privateHint() crdt.Hint {
	return crdt.Hint{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoTorrent, Size: 4 << 30, Quality: "bluray-1080p",
		InfoHash: "aabbccddeeff00112233445566778899aabbccdd", GUIDHash: crdt.HashGUID(leakyGUID), IndexerDef: "clubdef"}
}

func TestHintOnTheSameIndexerGrabsTheMatchingRelease(t *testing.T) {
	u := newUseNode(t)
	other := domain.Release{Title: "Other.Release", Protocol: domain.ProtoTorrent, InfoHash: "1111111111111111111111111111111111111111"}
	match := domain.Release{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoTorrent, InfoHash: "AABBCCDDEEFF00112233445566778899AABBCCDD"}
	u.f.releases["club"] = []domain.Release{other, match}
	u.wanted()
	u.hinted(privateHint())
	u.waitOut()
	asked, grabbed, searched := u.f.snapshot()
	if !slices.Equal(asked, []domain.ObjectKey{"club"}) || len(grabbed) != 1 || grabbed[0].Release.Title != match.Title || grabbed[0].Payload != nil {
		t.Fatalf("asked %v grabbed %+v", asked, grabbed)
	}
	if len(searched) != 0 {
		t.Fatalf("a normal search followed the hinted grab: %v", searched)
	}
	if ev := u.hintEvents(); len(ev) != 1 || ev[0].Outcome != "used" || ev[0].Peer != "ee" || ev[0].ItemKey != movieKey {
		t.Fatalf("hint events %+v", ev)
	}
	u.clock.Advance(24 * time.Hour)
	u.s.Settle()
	if _, grabbed, searched := u.f.snapshot(); len(grabbed) != 1 || len(searched) != 0 {
		t.Fatal("something ran after the grab")
	}
}

func TestHintMatchesByGUIDHash(t *testing.T) {
	u := newUseNode(t)
	h := privateHint()
	h.Protocol, h.InfoHash = domain.ProtoUsenet, ""
	u.f.releases["club"] = []domain.Release{{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoUsenet, GUID: "other"},
		{Title: "Some.Release.2021.1080p.nzb", Protocol: domain.ProtoUsenet, GUID: leakyGUID}}
	u.wanted()
	u.hinted(h)
	u.waitOut()
	if _, grabbed, _ := u.f.snapshot(); len(grabbed) != 1 || grabbed[0].Release.GUID != leakyGUID {
		t.Fatalf("grabbed %+v", grabbed)
	}
}

func TestPublicMagnetHintIsGrabbedWithItsPayload(t *testing.T) {
	u := newUseNode(t)
	h := privateHint()
	h.IndexerDef, h.Public = "thepiratebay", true
	h.Magnet, _ = crdt.BuildMagnet(h.InfoHash, h.Title, publicTrackers)
	u.wanted()
	u.hinted(h)
	u.waitOut()
	asked, grabbed, searched := u.f.snapshot()
	if len(asked) != 0 || len(grabbed) != 1 || len(searched) != 0 {
		t.Fatalf("asked %v grabbed %+v searched %v", asked, grabbed, searched)
	}
	g := grabbed[0]
	if g.Payload == nil || g.Payload.Kind != "magnet" || g.Payload.URL != h.Magnet || g.Release.Title != h.Title ||
		g.Release.InfoHash != h.InfoHash || g.Release.Size != h.Size || g.Release.Protocol != domain.ProtoTorrent {
		t.Fatalf("magnet grab %+v %+v", g.Release, g.Payload)
	}
}

func TestHintFallsBackToANormalSearch(t *testing.T) {
	cases := []struct {
		name    string
		hint    func() crdt.Hint
		club    []domain.Release
		reject  string
		outcome string
	}{
		{"no indexer", func() crdt.Hint { h := privateHint(); h.IndexerDef = "elsewhere"; return h }, nil, "", "no-indexer"},
		{"no match", privateHint, []domain.Release{{Title: "Other", Protocol: domain.ProtoTorrent}}, "", "no-match"},
		{"rejected", privateHint, []domain.Release{{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoTorrent,
			InfoHash: "aabbccddeeff00112233445566778899aabbccdd"}}, "quality not wanted", "rejected"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := newUseNode(t)
			u.f.releases["club"] = c.club
			if c.reject != "" {
				u.f.reject["Some.Release.2021.1080p"] = c.reject
			}
			u.wanted()
			u.hinted(c.hint())
			u.waitOut()
			if _, grabbed, searched := u.f.snapshot(); len(grabbed) != 0 || len(searched) != 1 {
				t.Fatalf("grabbed %v searched %v", grabbed, searched)
			}
			ev := u.hintEvents()
			if len(ev) != 1 || ev[0].Outcome != c.outcome || (c.reject != "" && ev[0].Reason != c.reject) {
				t.Fatalf("hint events %+v", ev)
			}
		})
	}
}

func TestNoHintMeansANormalSearch(t *testing.T) {
	u := newUseNode(t)
	u.wanted()
	u.waitOut()
	if _, _, searched := u.f.snapshot(); len(searched) != 1 || len(u.hintEvents()) != 0 {
		t.Fatalf("searched %v events %v", searched, u.hintEvents())
	}
}

func TestAHintArrivingEarlyIsUsedAtOnce(t *testing.T) {
	u := newUseNode(t)
	u.f.releases["club"] = []domain.Release{{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoTorrent,
		InfoHash: "aabbccddeeff00112233445566778899aabbccdd"}}
	u.wanted()
	u.clock.Advance(time.Minute)
	u.hinted(privateHint())
	u.clock.Advance(0) // the queue's timer is due now, not at the end of the hint wait
	u.s.Settle()
	if _, grabbed, _ := u.f.snapshot(); len(grabbed) != 1 {
		t.Fatalf("the hint waited for the due time: %v", grabbed)
	}
}

// A hint this store wrote that comes back is no news; one written by this
// node's earlier incarnation (before it lost its database) is.
func TestOnlyAHintOfAnotherStoreIsUsedAtOnce(t *testing.T) {
	u := newUseNode(t)
	u.f.releases["club"] = []domain.Release{{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoTorrent,
		InfoHash: "aabbccddeeff00112233445566778899aabbccdd"}}
	u.wanted()
	row, _, _ := u.st.Node(bg)
	for i, origin := range []string{crdt.OriginOf("sa", row.Incarnation), "sa~before"} {
		d, err := u.from(origin).PutHint(key2(t, movieKey), "", privateHint(), clubOnly{}.Trackers)
		if err != nil {
			t.Fatal(err)
		}
		u.receive(d)
		u.clock.Advance(0)
		u.s.Settle()
		if _, grabbed, _ := u.f.snapshot(); len(grabbed) != i {
			t.Fatalf("after the hint of %s: grabbed %v", origin, grabbed)
		}
	}
}

func TestAMalformedHintIsIgnored(t *testing.T) {
	u := newUseNode(t)
	u.wanted()
	bad := privateHint()
	bad.Public, bad.IndexerDef = true, "thepiratebay"
	bad.Magnet, _ = crdt.BuildMagnet(bad.InfoHash, bad.Title, []string{"http://tracker.example/announce?passkey=x"})
	d := remoteHintDelta(t, u, bad)
	u.receive(d)
	u.waitOut()
	if _, grabbed, searched := u.f.snapshot(); len(grabbed) != 0 || len(searched) != 1 {
		t.Fatalf("grabbed %v searched %v", grabbed, searched)
	}
}

// remoteHintDelta writes a hint a strict sender would refuse, as a
// misbehaving peer could.
func remoteHintDelta(t *testing.T, u *useNode, h crdt.Hint) crdt.Delta {
	t.Helper()
	anyTracker := func(string) []string { return []string{"http://tracker.example/announce?passkey=x"} }
	d, err := u.from("ee").PutHint(key2(t, movieKey), "", h, anyTracker)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// wantedFields monitor every episode and album of the test catalogue.
var wantedFields = map[domain.MediaKind][]string{
	domain.KindTV:    {"monitored", "season.1.monitored", "season.2.monitored", "episode.S01E01.monitored", "episode.S01E02.monitored", "episode.S02E01.monitored"},
	domain.KindMusic: {"monitored", "album." + albumA + ".monitored", "album." + albumB + ".monitored"},
}

func (u *useNode) replicate(key string, units ...string) {
	u.t.Helper()
	k := key2(u.t, key)
	u.receive(u.from("ee").Add(k))
	for _, f := range wantedFields[k.Kind()] {
		u.receive(u.set("ee", key, f, "true"))
	}
	for _, unit := range units {
		d, err := u.from("ee").PutHint(k, unit, privateHint(), clubOnly{}.Trackers)
		if err != nil {
			u.t.Fatal(err)
		}
		u.receive(d)
	}
	u.waitOut()
}

func TestHintedUnitsOfSeriesAndArtists(t *testing.T) {
	match := []domain.Release{{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoTorrent, InfoHash: "aabbccddeeff00112233445566778899aabbccdd"}}
	cases := []struct {
		name, key string
		units     []string
		grabs     int
		normal    bool
	}{
		{"season pack covers its episodes", "tv:tmdb:1399", []string{"S01", "S02E01"}, 2, false},
		{"an episode left without a hint", "tv:tmdb:1399", []string{"S01E01"}, 1, true},
		{"an unknown episode is skipped", "tv:tmdb:1399", []string{"S07E01"}, 0, true},
		{"every album hinted", "music:mb:" + artist, []string{albumA, albumB}, 2, false},
		{"an album left without a hint", "music:mb:" + artist, []string{albumA}, 1, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := newUseNode(t)
			u.lib.KnowSeries(1399, map[int]int{1: 2, 2: 1})
			u.lib.KnowArtist(artist, albumA, albumB)
			u.f.releases["club"] = match
			u.replicate(c.key, c.units...)
			_, grabbed, searched := u.f.snapshot()
			if len(grabbed) != c.grabs || (len(searched) == 1) != c.normal {
				t.Fatalf("grabbed %d searched %v", len(grabbed), searched)
			}
		})
	}
}

func TestSeasonPackHintTargetsTheSeason(t *testing.T) {
	u := newUseNode(t)
	u.lib.KnowSeries(1399, map[int]int{1: 2})
	u.f.releases["club"] = []domain.Release{{Title: "x", Protocol: domain.ProtoTorrent, InfoHash: "aabbccddeeff00112233445566778899aabbccdd"}}
	u.replicate("tv:tmdb:1399", "S01")
	s, _ := u.lib.TV().ByTMDB(1399)
	u.f.mu.Lock()
	defer u.f.mu.Unlock()
	if len(u.f.targets) != 1 || u.f.targets[0].Season != 1 || u.f.targets[0].Item.ID != s.ID || u.f.targets[0].Item.Variant != domain.VariantSeries {
		t.Fatalf("targets %+v", u.f.targets)
	}
}
