// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package unmapped

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestTargets(t *testing.T) {
	ix := NewIndex(catalog())
	movie := File{Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/x/whatever.mkv"}
	got := ix.Targets(movie, "DOCK", 20)
	if len(got) != 2 || got[0].Label != "Dockside (2026)" || got[0].Confidence != domain.ConfidenceLow || got[0].Reasons[0] != "picked by hand" {
		t.Fatalf("movies %+v", got)
	}
	if got := ix.Targets(movie, "", 3); len(got) != 3 {
		t.Errorf("limit: %d", len(got))
	}
	ep := File{Root: tvRoot, Kind: domain.KindTV, Path: tvRoot + "/x/Some Show - S01E03E04.mkv"}
	if got := ix.Targets(ep, "harbour", 20); len(got) != 1 || !slices.Equal(refs(got[0]), []int64{13, 14}) {
		t.Errorf("episodes %+v", got)
	}
	if got := ix.Targets(File{Root: tvRoot, Kind: domain.KindTV, Path: tvRoot + "/x/no numbers.mkv"}, "harbour", 20); len(got) != 0 {
		t.Errorf("a file without episode numbers: %+v", got)
	}
	track := File{Root: musicRoot, Kind: domain.KindMusic, Path: musicRoot + "/x/02 - Something.flac"}
	if got := ix.Targets(track, "example", 20); len(got) != 1 || !slices.Equal(refs(got[0]), []int64{101}) {
		t.Errorf("tracks %+v", got)
	}
	if got := ix.Targets(track, "nothing", 20); len(got) != 0 {
		t.Errorf("no match %+v", got)
	}
}

func TestTargetsListEveryMatchingSeriesAndAlbum(t *testing.T) {
	c := catalog()
	other := c.Series[0]
	other.Series.ID, other.Series.Title, other.Series.Path = 2, "Harbour Nights", tvRoot+"/Harbour Nights"
	c.Series = append(c.Series, other)
	more := c.Albums[0]
	more.Album.ID, more.Album.Title = 2, "Second Album"
	c.Albums = append(c.Albums, more)
	ix := NewIndex(c)
	ep := File{Root: tvRoot, Kind: domain.KindTV, Path: tvRoot + "/x/Some Show - S01E03.mkv"}
	if got := ix.Targets(ep, "harbour", 20); len(got) != 2 {
		t.Errorf("episodes %+v", got)
	}
	track := File{Root: musicRoot, Kind: domain.KindMusic, Path: musicRoot + "/x/02 - Something.flac"}
	if got := ix.Targets(track, "example", 20); len(got) != 2 {
		t.Errorf("tracks %+v", got)
	}
}

func TestOwnerIsTheItemOfTheKind(t *testing.T) {
	ix := NewIndex(catalog())
	if i, ok := ix.owner(movieRoot+"/Dockside (2026)/a.mkv", domain.KindTV); ok || i != 0 {
		t.Errorf("another kind's folder: %d %v", i, ok)
	}
	if i, ok := ix.owner(movieRoot+"/Dockside (1990)/a.mkv", domain.KindMovie); !ok || ix.movies[i].ID != 2 {
		t.Errorf("own folder: %d %v", i, ok)
	}
}
