// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package decide

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
)

func bookProfile(t *testing.T, key string) QualityProfile {
	t.Helper()
	for _, p := range DefaultProfiles(domain.KindBook) {
		if p.Key() == key {
			return p
		}
	}
	t.Fatalf("no book profile %s", key)
	return QualityProfile{}
}

func TestBookLaddersOrder(t *testing.T) {
	ids := func(l []Quality) string {
		var out []string
		for _, q := range l {
			out = append(out, string(q.ID))
		}
		return strings.Join(out, " ")
	}
	if got := ids(BookLadder(parse.BookEbook)); got != "ebook-unknown ebook-pdf ebook-mobi ebook-azw3 ebook-epub" {
		t.Fatalf("ebook ladder %s", got)
	}
	if got := ids(BookLadder(parse.BookAudiobook)); got != "audiobook-unknown audiobook-mp3-low audiobook-mp3 audiobook-m4b audiobook-flac" {
		t.Fatalf("audiobook ladder %s", got)
	}
	for id, fam := range map[QualityID]Family{"ebook-epub": FamilyEbook, "audiobook-m4b": FamilyAudiobook, "flac": FamilyAudio, "webdl-1080p": FamilyVideo} {
		if got := FamilyOf(id); got != fam {
			t.Errorf("%s: %s, want %s", id, got, fam)
		}
	}
	if q, ok := LookupQuality("ebook-epub"); !ok || q.Name != "EPUB" {
		t.Fatalf("lookup %+v", q)
	}
}

func TestBookQualityOf(t *testing.T) {
	cases := []struct {
		title     string
		cats      []int
		fallback  parse.BookFamily
		id        QualityID
		confident bool
	}{
		{"A - B (2001) [EPUB]", nil, "", "ebook-epub", true},
		{"A - B (2001) [AZW3]", nil, "", "ebook-azw3", true},
		{"A - B (2001) [MOBI]", nil, "", "ebook-mobi", true},
		{"A - B (2001) [PDF]", nil, "", "ebook-pdf", true},
		{"A - B (2001) eBook", nil, "", "ebook-unknown", false},
		{"A - B (Unabridged) [M4B]", nil, "", "audiobook-m4b", true},
		{"A - B [MP3 128kbps]", []int{3030}, "", "audiobook-mp3", true},
		{"A - B [MP3 48kbps]", []int{3030}, "", "audiobook-mp3-low", true},
		{"A - B [MP3]", []int{3030}, "", "audiobook-mp3", false},
		{"A - B [FLAC]", []int{3030}, "", "audiobook-flac", true},
		{"A - B audiobook", nil, "", "audiobook-unknown", false},
		{"A - B", []int{7020}, "", "ebook-unknown", false},
		{"A - B", nil, parse.BookAudiobook, "audiobook-unknown", false},
		{"A - B", nil, "", "ebook-unknown", false},
	}
	for _, c := range cases {
		q, confident := BookQualityOf(parse.ParseBook(c.title), c.cats, c.fallback)
		if q.ID != c.id || confident != c.confident {
			t.Errorf("%q %v: %s %v, want %s %v", c.title, c.cats, q.ID, confident, c.id, c.confident)
		}
	}
}

func TestShippedBookProfiles(t *testing.T) {
	eb, ab := bookProfile(t, "ebook"), bookProfile(t, "audiobook")
	if eb.Spec().Cutoff != "ebook-epub" || ab.Spec().Cutoff != "audiobook-m4b" || eb.Spec().Name != "Ebook" {
		t.Fatalf("cutoffs %+v %+v", eb.Spec(), ab.Spec())
	}
	if _, ok := eb.Rank("ebook-unknown"); ok {
		t.Fatal("the shipped ebook profile allows nothing unknown")
	}
	if _, ok := ab.Rank("audiobook-mp3-low"); ok {
		t.Fatal("the shipped audiobook profile starts at mp3")
	}
	if !IsBuiltinKey("ebook") || !IsBuiltinKey("audiobook") {
		t.Fatal("book profiles are built-in")
	}
	if p, ok := Lookup(domain.KindBook, "audiobook"); !ok || p.Key() != "audiobook" {
		t.Fatal("catalog lookup")
	}
	if !BelowFloor("ebook-unknown") || !BelowFloor("audiobook-unknown") || BelowFloor("audiobook-mp3-low") {
		t.Fatal("book floors")
	}
}

func TestProfilesStayOnOneLadder(t *testing.T) {
	refused := map[string]ProfileSpec{
		"ebook and audiobook": {Name: "x", Kind: domain.KindBook, Groups: single("ebook-epub", "audiobook-m4b"), Cutoff: "ebook-epub"},
		"book and audio":      {Name: "x", Kind: domain.KindBook, Groups: single("ebook-epub", "flac"), Cutoff: "ebook-epub"},
		"video and book":      {Name: "x", Kind: domain.KindMovie, Groups: single("webdl-1080p", "ebook-epub"), Cutoff: "webdl-1080p"},
		"book with tv":        {Name: "x", Kinds: []domain.MediaKind{domain.KindBook, domain.KindTV}, Groups: single("ebook-epub"), Cutoff: "ebook-epub"},
	}
	for name, spec := range refused {
		if _, err := NewQualityProfile(spec); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := NewQualityProfile(ProfileSpec{Name: "x", Kind: domain.KindBook, Groups: single("audiobook-mp3-low", "audiobook-flac"),
		Cutoff: "audiobook-flac"}); err != nil {
		t.Fatalf("an audiobook profile: %v", err)
	}
	doc := ProfileDoc{Key: "mybook", Name: "My book", Kinds: []domain.MediaKind{domain.KindBook},
		Groups: []GroupDoc{{Qualities: []QualityID{"ebook-azw3", "ebook-epub"}}}, Cutoff: "ebook-epub"}
	if _, errs := CompileProfile(doc, nil); len(errs) > 0 {
		t.Fatalf("a custom ebook profile compiles: %v", errs)
	}
	doc.Groups = append(doc.Groups, GroupDoc{Qualities: []QualityID{"audiobook-m4b"}})
	if _, errs := CompileProfile(doc, nil); len(errs) != 1 || errs[0].Path != "groups.1.qualities.0" {
		t.Fatalf("mixed families: %v", errs)
	}
	doc.Groups = []GroupDoc{{Qualities: []QualityID{"ebook-epub"}}}
	doc.Kinds = []domain.MediaKind{domain.KindBook, domain.KindMusic}
	if _, errs := CompileProfile(doc, nil); len(errs) == 0 || errs[0].Path != "kinds" {
		t.Fatalf("book with music: %v", errs)
	}
	doc.Kinds = []domain.MediaKind{domain.KindMusic}
	if _, errs := CompileProfile(doc, nil); len(errs) == 0 || errs[0].Path != "groups.0.qualities.0" {
		t.Fatalf("book quality in a music profile: %v", errs)
	}
}

func TestBookDecisionUsesTheBookLadderAndSizes(t *testing.T) {
	item := func(variant string, profile QualityProfile, runtime int) Item {
		return Item{Ref: domain.ItemRef{Kind: domain.KindBook, ID: 1, Variant: variant}, Monitored: true, Available: true,
			RuntimeMinutes: runtime, Profile: profile}
	}
	decideTitle := func(it Item, title string, size int64, cats ...int) domain.Decision {
		rel := domain.Release{ID: title, Title: title, Protocol: domain.ProtoTorrent, Size: size, Seeders: 5, Categories: cats}
		return Decide(Input{Release: rel, Parsed: parse.ParseRelease(title), Item: it})
	}
	eb := item("ebook", bookProfile(t, "ebook"), 0)
	if d := decideTitle(eb, "Ada Quill - Glass Rivers (2001) [EPUB]", 2e6); !d.Accepted || d.Quality != "EPUB" {
		t.Fatalf("epub: %+v", d)
	}
	// 600 default minutes at 1 MB/min: at most 600 MB
	if d := decideTitle(eb, "Ada Quill - Glass Rivers (2001) [EPUB]", 700e6); d.Accepted {
		t.Fatalf("oversized ebook accepted: %+v", d)
	}
	if d := decideTitle(eb, "Ada Quill - Glass Rivers (Unabridged) [M4B]", 300e6); d.Accepted {
		t.Fatalf("an audiobook accepted by the ebook profile: %+v", d)
	}
	ab := item("audiobook", bookProfile(t, "audiobook"), 300)
	if d := decideTitle(ab, "Ada Quill - Glass Rivers [MP3 128kbps]", 200e6, 3030); !d.Accepted || d.Quality != "Audiobook MP3" {
		t.Fatalf("mp3 audiobook: %+v", d)
	}
	// 300 known minutes at 2 MB/min: at most 600 MB
	if d := decideTitle(ab, "Ada Quill - Glass Rivers [MP3 128kbps]", 700e6, 3030); d.Accepted {
		t.Fatalf("oversized audiobook accepted: %+v", d)
	}
	m4b, mp3 := decideTitle(ab, "Ada Quill - Glass Rivers [M4B]", 200e6), decideTitle(ab, "Ada Quill - Glass Rivers [MP3 128kbps]", 200e6, 3030)
	if !m4b.Accepted || m4b.RankKey <= mp3.RankKey {
		t.Fatalf("m4b ranks above mp3: %s vs %s", m4b.RankKey, mp3.RankKey)
	}
	if DefaultDefinitions().For("ebook-epub").Max() != 1 || DefaultDefinitions().For("audiobook-flac").Max() != 12 {
		t.Fatal("book definitions")
	}
}

func TestShippedBookSizeDefinitions(t *testing.T) {
	want := map[QualityID][3]float64{
		"ebook-unknown": {0, 0.05, 1}, "ebook-pdf": {0, 0.05, 1}, "ebook-mobi": {0, 0.05, 1}, "ebook-azw3": {0, 0.05, 1},
		"ebook-epub": {0, 0.05, 1}, "audiobook-unknown": {0, 0.5, 12}, "audiobook-mp3-low": {0, 0.25, 1},
		"audiobook-mp3": {0.2, 0.5, 2}, "audiobook-m4b": {0.2, 0.5, 2}, "audiobook-flac": {1, 5, 12},
	}
	for id, w := range want {
		d := Definitions{}.For(id)
		if got := [3]float64{d.Min(), d.Preferred(), d.Max()}; got != w {
			t.Errorf("%s: %v, want %v", id, got, w)
		}
	}
}

func TestShippedBookProfilesUpgrade(t *testing.T) {
	for _, key := range []string{"ebook", "audiobook"} {
		if !bookProfile(t, key).Spec().Upgrades {
			t.Errorf("%s does not upgrade", key)
		}
	}
}

func TestMP3AudiobookAtTheLowBitrateIsNotLow(t *testing.T) {
	b := parse.BookRelease{Container: parse.Field[parse.BookContainer]{Value: parse.ContainerMP3, Known: true}, Bitrate: parse.Field[int]{Value: lowBitrate, Known: true}}
	if q, _ := BookQualityOf(b, nil, parse.BookAudiobook); q.ID != "audiobook-mp3" {
		t.Fatalf("%d kbps: %s", lowBitrate, q.ID)
	}
}
