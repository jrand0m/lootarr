// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package decide

import (
	"reflect"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

// capped is a 720p/1080p web and Blu-ray profile with a 10 GB movie and
// 3 GB episode ceiling.
func capped(t *testing.T) QualityProfile {
	t.Helper()
	p, err := NewQualityProfile(ProfileSpec{Name: "capped", Kinds: []domain.MediaKind{domain.KindTV, domain.KindMovie}, Upgrades: true,
		Groups: []QualityGroup{group("720p", "webdl-720p", "bluray-720p"), group("1080p", "webdl-1080p", "bluray-1080p")},
		Cutoff: "webdl-1080p", Ceilings: Ceilings{Movie: 10 * gb, Episode: 3 * gb}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCeilingsPerKind(t *testing.T) {
	p := capped(t)
	cases := []struct {
		kind domain.MediaKind
		want int64
		ok   bool
	}{{domain.KindMovie, 10 * gb, true}, {domain.KindTV, 3 * gb, true}, {domain.KindMusic, 0, false}}
	for _, c := range cases {
		if got, ok := p.Ceiling(c.kind); got != c.want || ok != c.ok {
			t.Errorf("%s: %d %v", c.kind, got, ok)
		}
	}
	if _, ok := profile(t, "HD-1080p").Ceiling(domain.KindMovie); ok {
		t.Fatal("a shipped profile has no ceiling")
	}
}

func TestOverCeiling(t *testing.T) {
	p := capped(t)
	cases := []struct {
		kind domain.MediaKind
		size int64
		want bool
	}{
		{domain.KindMovie, 10 * gb, false}, {domain.KindMovie, 10*gb + 1, true},
		{domain.KindTV, 3 * gb, false}, {domain.KindTV, 3*gb + 1, true},
		{domain.KindMusic, 100 * gb, false},
	}
	for _, c := range cases {
		if got := p.OverCeiling(c.kind, c.size); got != c.want {
			t.Errorf("%s %d: %v", c.kind, c.size, got)
		}
	}
	if profile(t, "HD-1080p").OverCeiling(domain.KindMovie, 49*gb) {
		t.Fatal("no ceiling: never over")
	}
}

func TestAllowsAndBeyond(t *testing.T) {
	p := capped(t)
	cases := []struct {
		q              QualityID
		allows, beyond bool
	}{
		{"webdl-1080p", true, false},
		{"bluray-720p", true, false},
		{"sdtv", false, false},          // below the profile: still upgradable
		{"hdtv-1080p", false, false},    // under the best allowed rung
		{"remux-1080p", false, true},    // above the best allowed rung
		{"webdl-2160p", false, true},    // 4K under a 1080p profile
		{"not-a-quality", false, false}, // unknown ids are never beyond
	}
	for _, c := range cases {
		if got := p.Allows(c.q); got != c.allows {
			t.Errorf("Allows(%s) = %v", c.q, got)
		}
		if got := p.Beyond(c.q); got != c.beyond {
			t.Errorf("Beyond(%s) = %v", c.q, got)
		}
	}
	lowest, err := NewQualityProfile(ProfileSpec{Name: "lowest", Kind: domain.KindMovie, Groups: single("unknown"), Cutoff: "unknown"})
	if err != nil {
		t.Fatal(err)
	}
	if !lowest.Beyond("cam") || lowest.Beyond("unknown") || lowest.Beyond("not-a-quality") {
		t.Fatal("one rung above the lowest profile is beyond it")
	}
	music := DefaultProfiles(domain.KindMusic)[0]
	if music.Beyond("webdl-2160p") {
		t.Fatal("a music profile does not judge video files")
	}
}

func TestOverLimits(t *testing.T) {
	p := capped(t)
	file := func(q string, size int64, kind domain.MediaKind) domain.LibraryFile {
		return domain.LibraryFile{Quality: q, Size: size, Item: domain.ItemRef{Kind: kind, ID: 1}}
	}
	cases := []struct {
		name string
		f    domain.LibraryFile
		want string
	}{
		{"in limits", file("webdl-1080p", 8*gb, domain.KindMovie), ""},
		{"4K", file("webdl-2160p", 8*gb, domain.KindMovie), LimitAbove},
		{"too big movie", file("bluray-1080p", 12*gb, domain.KindMovie), LimitSize},
		{"too big episode", file("webdl-1080p", 4*gb, domain.KindTV), LimitSize},
		{"4K and too big", file("bluray-2160p", 40*gb, domain.KindMovie), LimitAbove},
		{"below the profile", file("sdtv", 1*gb, domain.KindTV), ""},
	}
	for _, c := range cases {
		if got := p.OverLimits(c.f); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

func TestCurrentOf(t *testing.T) {
	f := domain.LibraryFile{Quality: "webdl-1080p", FormatScore: 40, Group: "GRP", Revision: 2, Size: 5 * gb, Replace: true}
	want := CurrentFile{Quality: "webdl-1080p", FormatScore: 40, Group: "GRP", Revision: 2, Size: 5 * gb, Replace: true}
	if got := CurrentOf(f); got != want {
		t.Fatalf("%+v", got)
	}
}

func TestBoundsWithProfileCeiling(t *testing.T) {
	def := DefaultDefinitions().For("bluray-1080p") // 70 MB/min: 8.4 GB at 120 min
	cases := []struct {
		name    string
		ceiling int64
		runtime int
		max     int64
		limit   bool
		kind    bool
	}{
		{"no profile ceiling", 0, 120, 8_400_000_000, false, false},
		{"profile ceiling above the definition", 10 * gb, 120, 8_400_000_000, false, false},
		{"profile ceiling decides", 10 * gb, 180, 10 * gb, true, false},
		{"kind ceiling below the profile ceiling", 60 * gb, 900, 50 * gb, false, true},
	}
	for _, c := range cases {
		b := boundsWithin(def, domain.KindMovie, c.runtime, c.ceiling)
		if b.Max != c.max || b.Limit != c.limit || b.Ceiling != c.kind || b.Preferred > b.Max {
			t.Errorf("%s: %+v", c.name, b)
		}
	}
}

// The profile's Bounds is the definition's range under its own ceiling, per kind.
func TestProfileBoundsAppliesItsCeilingPerKind(t *testing.T) {
	p, defs := capped(t), DefaultDefinitions()
	movie := p.Bounds(defs, "bluray-1080p", domain.KindMovie, 180)
	episode := p.Bounds(defs, "bluray-1080p", domain.KindTV, 60)
	plain := Bounds(defs.For("bluray-1080p"), domain.KindMovie, 120)
	if movie.Max != 10*gb || !movie.Limit || episode.Max != 3*gb || !episode.Limit {
		t.Fatalf("movie %+v episode %+v", movie, episode)
	}
	if b := p.Bounds(defs, "bluray-1080p", domain.KindMovie, 120); b != plain {
		t.Fatalf("under the ceiling: %+v want %+v", b, plain)
	}
}

func TestDecide_ProfileCeilingSaysYourLimit(t *testing.T) {
	in := input(t, "Movie.2020.1080p.BluRay.DDP5.1.x264-GRP", 12*gb)
	in.Item.Profile = capped(t)
	in.Item.RuntimeMinutes = 200 // the definition alone would allow 14 GB
	d := Decide(in)
	if got := ruleIDs(d); !reflect.DeepEqual(got, []string{"size.max"}) {
		t.Fatalf("reasons %v", got)
	}
	r := d.Reasons[0]
	if !strings.HasSuffix(r.Summary, "(your limit)") || r.Values["profileCeiling"] != true {
		t.Fatalf("reason %+v", r)
	}
	in.Release.Size = 9 * gb
	if d := Decide(in); !d.Accepted {
		t.Fatalf("under the limit: %v", d.Reasons)
	}
}

func TestCeilingsDocRoundTripAndChecks(t *testing.T) {
	doc := validProfile()
	doc.Ceilings = &CeilingsDoc{Movie: 10, Episode: 3}
	p, es := CompileProfile(doc, testFormats(t))
	if len(es) > 0 {
		t.Fatal(es)
	}
	if got, _ := p.Ceiling(domain.KindTV); got != 3*gb {
		t.Fatalf("episode ceiling %d", got)
	}
	if got := p.Doc(); !reflect.DeepEqual(got.Ceilings, doc.Ceilings) {
		t.Fatalf("round trip %+v", got.Ceilings)
	}
	if got := profileWithout(t).Doc().Ceilings; got != nil {
		t.Fatalf("no ceilings stays nil: %+v", got)
	}
	cases := map[string]struct {
		c    CeilingsDoc
		path string
	}{
		"negative movie":    {CeilingsDoc{Movie: -1}, "ceilings.movie"},
		"movie over kind":   {CeilingsDoc{Movie: 51}, "ceilings.movie"},
		"tiny episode":      {CeilingsDoc{Episode: 0.05}, "ceilings.episode"},
		"episode over kind": {CeilingsDoc{Episode: 15.5}, "ceilings.episode"},
		"negative episode":  {CeilingsDoc{Episode: -2}, "ceilings.episode"},
		"tiny movie":        {CeilingsDoc{Movie: 0.09}, "ceilings.movie"},
	}
	for name, c := range cases {
		d := validProfile()
		d.Ceilings = &c.c
		if _, es := CompileProfile(d, testFormats(t)); !contains(fieldsOf(es), c.path) {
			t.Errorf("%s: %v", name, es)
		}
	}
	edge := validProfile()
	edge.Ceilings = &CeilingsDoc{Movie: 50, Episode: 0.1}
	if _, es := CompileProfile(edge, testFormats(t)); len(es) > 0 {
		t.Fatalf("edges are allowed: %v", es)
	}
}

func profileWithout(t *testing.T) QualityProfile {
	t.Helper()
	p, es := CompileProfile(validProfile(), testFormats(t))
	if len(es) > 0 {
		t.Fatal(es)
	}
	return p
}

// Edge values: a zero ceiling is no ceiling and no error; a refused value
// leaves no ceiling; a one-byte ceiling still counts; a definition maximum
// equal to the ceiling is the definition's, not the limit's.
func TestCeilingEdges(t *testing.T) {
	var e errs
	if got := checkCeilings(&e, &CeilingsDoc{Movie: 0, Episode: 2}); len(e) != 0 || got != (Ceilings{Episode: 2 * gb}) {
		t.Fatalf("zero movie ceiling: %+v %v", got, e)
	}
	if got := checkCeilings(&e, &CeilingsDoc{Movie: 80, Episode: 0.01}); len(e) != 2 || got != (Ceilings{}) {
		t.Fatalf("refused values keep no ceiling: %+v %v", got, e)
	}
	tiny, err := NewQualityProfile(ProfileSpec{Name: "tiny", Kind: domain.KindMovie, Groups: single("webdl-1080p"), Cutoff: "webdl-1080p", Ceilings: Ceilings{Movie: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := tiny.Ceiling(domain.KindMovie); c != 1 || !ok {
		t.Fatalf("one-byte ceiling: %d %v", c, ok)
	}
	def := DefaultDefinitions().For("bluray-1080p")
	if b := boundsWithin(def, domain.KindMovie, 120, 1); b.Max != 1 || !b.Limit {
		t.Fatalf("one-byte ceiling decides: %+v", b)
	}
	plain := Bounds(def, domain.KindMovie, 120)
	if b := boundsWithin(def, domain.KindMovie, 120, plain.Max); b.Max != plain.Max || b.Limit {
		t.Fatalf("equal ceiling: %+v", b)
	}
}
