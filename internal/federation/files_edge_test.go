// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/music"
	"os"
)

// newServerWith is a server whose ports more adjusts before it starts.
func newServerWith(t *testing.T, tweak func(*config.Federation), more func(sv *server, d *federation.Deps)) *server {
	t.Helper()
	sv := &server{node: newNode(t, tweak), files: fedtest.NewFiles(), root: t.TempDir(), clock: newVirtualClock()}
	sv.deps = func(d *federation.Deps) {
		d.Library, d.TransferClock = sv.files, sv.clock
		d.Roots = func(domain.MediaKind) []string { return []string{sv.root} }
		more(sv, d)
	}
	sv.start()
	return sv
}

func (sv *server) manifestCode(key string) int {
	return sv.get(itemPath(key)+"/manifest", nil).Code
}

func TestTheDownloaderRunsOnlyWhileAPeerAllowsFetching(t *testing.T) {
	sv := newServer(t, nil)
	if _, ok := sv.s.Downloader(); ok {
		t.Fatal("a downloader without a peer that allows fetching")
	}
	fetching := newServer(t, func(c *config.Federation) {
		p := c.Peers["ee"]
		p.Fallback.Stalled = "manual"
		c.Peers["ee"] = p
		c.Transfers.StagingDir = t.TempDir()
	})
	if _, ok := fetching.s.Downloader(); !ok {
		t.Fatal("no downloader although ee allows fetching")
	}
	fetching.s.Stop()
	if _, ok := fetching.s.Downloader(); ok {
		t.Fatal("a downloader after the service stopped")
	}
}

func TestAFileIndexThatIsNoListedPositionIsNotHeld(t *testing.T) {
	sv := newServer(t, nil)
	m := sv.addMovie(603)
	sv.put(m.Ref(), "Movies/M/m.mkv", []byte("body"))
	man := sv.manifest("movie:tmdb:603", "")
	for _, index := range []string{"x", "-1"} {
		path := itemPath("movie:tmdb:603") + "/files/" + index + "?etag=" + man.ETag
		if w := sv.get(path, nil); w.Code != http.StatusNotFound {
			t.Fatalf("index %q: %d", index, w.Code)
		}
	}
}

func TestTheManifestIsNamedAfterTheUnitsHint(t *testing.T) {
	sv := newServer(t, nil)
	m := sv.addMovie(603)
	sv.put(m.Ref(), "Movies/The Matrix (1999)/m.mkv", []byte("body"))
	if got := sv.manifest("movie:tmdb:603", "").Release; got != "The Matrix (1999)" {
		t.Fatalf("release without a hint %q, want the folder name", got)
	}
	d, err := sv.from("ee").PutHint(key2(t, movieKey), "", privateHint(), clubOnly{}.Trackers)
	if err != nil {
		t.Fatal(err)
	}
	sv.receive(d)
	if got := sv.manifest("movie:tmdb:603", "").Release; got != privateHint().Title {
		t.Fatalf("release %q, want the hint's title", got)
	}
}

func TestNothingIsServedWithoutALibrary(t *testing.T) {
	sv := newServerWith(t, nil, func(_ *server, d *federation.Deps) { d.Library = nil })
	sv.addMovie(603)
	if code := sv.manifestCode("movie:tmdb:603"); code != http.StatusNotFound {
		t.Fatalf("manifest without a library: %d", code)
	}
}

func TestFilesOfAnItemNotInThisLibraryAreNeverServed(t *testing.T) {
	sv := newServer(t, nil)
	sv.put(domain.ItemRef{Kind: domain.KindMovie}, "Movies/Stray/s.mkv", []byte("stray")) // a file of no local item
	if code := sv.manifestCode("movie:tmdb:604"); code != http.StatusNotFound {
		t.Fatalf("an item this node does not hold: %d", code)
	}
}

func TestMissingFilesAndLinksInsideTheRootAreNotServed(t *testing.T) {
	sv := newServer(t, nil)
	m := sv.addMovie(603)
	sv.files.Add(m.Ref(), filepath.Join(sv.root, "Movies", "gone.mkv"), "bluray-1080p")
	if code := sv.manifestCode("movie:tmdb:603"); code != http.StatusNotFound {
		t.Fatalf("a missing file: %d", code)
	}
	m2 := sv.addMovie(604)
	target := sv.put(domain.ItemRef{Kind: domain.KindMovie, ID: 9999}, "Movies/real.mkv", []byte("inside"))
	link := filepath.Join(sv.root, "Movies", "link.mkv")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	sv.files.Add(m2.Ref(), link, "bluray-1080p")
	if code := sv.manifestCode("movie:tmdb:604"); code != http.StatusNotFound {
		t.Fatalf("a symlink inside the root: %d", code)
	}
}

func TestAMissingRootFolderHoldsNothing(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone")
	sv := newServerWith(t, nil, func(_ *server, d *federation.Deps) {
		d.Roots = func(domain.MediaKind) []string { return []string{missing} }
	})
	m := sv.addMovie(603)
	sv.put(m.Ref(), "Movies/M/m.mkv", []byte("body"))
	if code := sv.manifestCode("movie:tmdb:603"); code != http.StatusNotFound {
		t.Fatalf("a file under no existing root: %d", code)
	}
}

func TestUploadsShareOneBucketThatFollowsTheLimit(t *testing.T) {
	sv := newServer(t, func(c *config.Federation) { c.Transfers.MaxUploads, c.Transfers.UploadLimit = 2, 1000 })
	m := sv.addMovie(603)
	sv.put(m.Ref(), "Movies/M/m.mkv", make([]byte, 1000))
	man := sv.manifest("movie:tmdb:603", "")
	read := func() time.Duration {
		before := sv.clock.total()
		if w := sv.file("movie:tmdb:603", "", man.ETag, 0, ""); w.Code != http.StatusOK {
			t.Fatalf("read: %d", w.Code)
		}
		return sv.clock.total() - before
	}
	first, second := read(), read()
	if second != first+time.Second {
		t.Fatalf("reads waited %v then %v: the second must also wait off the first's 1000 bytes", first, second)
	}
	sv.cfg.Transfers.UploadLimit = 1 << 20
	if got := read(); got != 0 {
		t.Fatalf("after raising the limit a read waited %v", got)
	}
}

// sameIDs reports every file under id 1, as a music library numbers its
// tracks apart from other files.
type sameIDs struct{ *fedtest.Files }

func (s sameIDs) FilesOf(ctx context.Context, item domain.ItemRef) ([]domain.LibraryFile, error) {
	fs, err := s.Files.FilesOf(ctx, item)
	for i := range fs {
		fs[i].ID = 1
	}
	return fs, err
}

func TestATrackAndAFileWithTheSameIDKeepTheirOwnChecksums(t *testing.T) {
	sv := newServerWith(t, nil, func(sv *server, d *federation.Deps) { d.Library = sameIDs{sv.files} })
	m := sv.addMovie(603)
	sv.put(m.Ref(), "Movies/M/m.mkv", []byte("aaaa"))
	sv.lib.KnowArtist(artist, albumA)
	ar, _, _ := sv.lib.Music().Add(bg, music.AddRequest{MBID: artist})
	sv.deliver()
	albums, _ := sv.lib.Music().Albums(bg, ar.ID)
	sv.put(albums[0].Ref(), "Music/A/01.flac", []byte("bbbb"))
	if got := sv.manifest("movie:tmdb:603", "").Files[0].SHA256; got != sha([]byte("aaaa")) {
		t.Fatalf("movie checksum %s", got)
	}
	if got := sv.manifest("music:mb:"+artist, albumA).Files[0].SHA256; got != sha([]byte("bbbb")) {
		t.Fatalf("track checksum %s, want its own", got)
	}
}
