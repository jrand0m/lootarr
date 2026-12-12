// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"context"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/store"
)

const (
	// fixtureClient is the download client the torrent records belong to.
	fixtureClient = "qbittorrent"
	// metadataSize is the size of each record's .torrent file, give or take
	// one piece hash.
	metadataSize = 50 << 10
	pieceLength  = 4 << 20
)

// fixtureNow is when the fixture's torrents were last seen.
var fixtureNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// fixtureTrackers are a torrent's trackers, one with a passkey in its path.
var fixtureTrackers = []string{
	"udp://tracker.example.org:1337/announce",
	"https://tracker.example.net:443/0123456789abcdef0123456789abcdef/announce",
	"udp://open.example.com:6969/announce",
	"http://bt.example.org:80/announce",
}

// fixtureTorrent is one archived torrent of the fixture.
type fixtureTorrent struct {
	seen  store.TorrentSeen
	files []lifecycle.File
}

// addTorrents adds n torrent records of a client to the database in dir
// through the archive, each with its files and a cached identity check, and
// with its .torrent bytes when metadata is set. One in ten is private.
func addTorrents(dir string, n int, metadata bool) (err error) {
	ctx := context.Background()
	st, err := store.Open(ctx, dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	ts := make([]fixtureTorrent, n)
	seen := make([]store.TorrentSeen, n)
	for i := range ts {
		ts[i] = newTorrent(i + 1)
		seen[i] = ts[i].seen
	}
	ids, err := st.Torrents().Upsert(ctx, fixtureClient, seen, fixtureNow)
	for i := 0; err == nil && i < n; i++ {
		err = describe(ctx, st.Torrents(), ids[ts[i].seen.InfoHash], i+1, ts[i], metadata)
	}
	return err
}

// describe stores one record's files, identity check and metadata.
func describe(ctx context.Context, r store.Torrents, id int64, i int, t fixtureTorrent, metadata bool) error {
	err := errors.Join(r.SetFiles(ctx, id, t.files),
		r.SetVerdict(ctx, id, lifecycle.VerdictInLibrary, verdictFiles(i, t.files), fixtureNow))
	if err != nil || !metadata {
		return err
	}
	return r.PutMetadata(ctx, id, metainfo(t, i), t.seen.Private, fixtureNow)
}

// newTorrent is the i-th fixture torrent: a movie release with a sample, an
// info file and subtitles, matching the i-th fixture movie.
func newTorrent(i int) fixtureTorrent {
	name := fmt.Sprintf("Fixture.Movie.%d.%d.1080p.BluRay.x264-FIXTURE", i, 1950+i%75)
	sum := sha1.Sum([]byte(name))
	hash := hex.EncodeToString(sum[:])
	files := []lifecycle.File{
		{Path: name + "/" + name + ".mkv", Size: int64(4+i%9) << 30},
		{Path: name + "/" + name + ".nfo", Size: 4 << 10},
		{Path: name + "/Sample/sample.mkv", Size: 50 << 20},
		{Path: name + "/Subs/English.srt", Size: 90 << 10},
	}
	var size int64
	for _, f := range files {
		size += f.Size
	}
	m, _ := lifecycle.ParseMagnet(magnet(hash, name))
	done := fixtureNow.Add(-time.Duration(i) * time.Hour)
	phases := []lifecycle.Phase{lifecycle.PhaseSeeding, lifecycle.PhaseStopped, lifecycle.PhaseSeedQueued}
	return fixtureTorrent{files: files, seen: store.TorrentSeen{InfoHash: hash, Name: name, Category: "movies",
		Magnet: magnet(hash, name), SavePath: "/downloads/movies", Size: size, Private: i%10 == 0,
		Trackers: lifecycle.Origins(m.Trackers), Phase: phases[i%len(phases)], CompletedOn: &done}}
}

// magnet is a torrent's magnet link with its name and every tracker.
func magnet(hash, name string) string {
	var b strings.Builder
	b.WriteString("magnet:?xt=urn:btih:" + hash + "&dn=" + url.QueryEscape(name))
	for _, tr := range fixtureTrackers {
		b.WriteString("&tr=" + url.QueryEscape(tr))
	}
	return b.String()
}

// verdictFiles is an identity check that finds the video and the subtitles
// in the library and the rest as extras.
func verdictFiles(i int, files []lifecycle.File) []lifecycle.FileVerdict {
	mod := fixtureNow.Add(-time.Duration(i) * time.Hour)
	lib := mod.Add(time.Minute)
	return []lifecycle.FileVerdict{
		{Path: files[0].Path, Class: lifecycle.ClassShared, LibraryFile: int64(i), Size: files[0].Size, ModTime: mod, LibModTime: lib, Importable: true},
		{Path: files[1].Path, Class: lifecycle.ClassNone, Size: files[1].Size, ModTime: mod},
		{Path: files[2].Path, Class: lifecycle.ClassNone, Size: files[2].Size, ModTime: mod},
		{Path: files[3].Path, Class: lifecycle.ClassCopy, LibraryFile: int64(100000 + i), Size: files[3].Size, ModTime: mod, LibModTime: lib, Importable: true},
	}
}

// metainfo encodes a torrent's multi-file .torrent, its piece hashes
// (random, as real ones are) filling it to metadataSize.
func metainfo(t fixtureTorrent, i int) []byte {
	var head strings.Builder
	fmt.Fprintf(&head, "d8:announce%s13:announce-listl", bstr(fixtureTrackers[0]))
	for _, tr := range fixtureTrackers {
		fmt.Fprintf(&head, "l%se", bstr(tr))
	}
	fmt.Fprintf(&head, "e10:created by%s13:creation datei%de4:infod5:filesl", bstr("budgetfixture"), fixtureNow.Unix())
	root := t.seen.Name + "/"
	for _, f := range t.files {
		fmt.Fprintf(&head, "d6:lengthi%de4:pathl", f.Size)
		for _, part := range strings.Split(strings.TrimPrefix(f.Path, root), "/") {
			head.WriteString(bstr(part))
		}
		head.WriteString("ee")
	}
	fmt.Fprintf(&head, "e4:name%s12:piece lengthi%de6:pieces", bstr(t.seen.Name), pieceLength)
	const tail, prefix = "ee", len("51200:")
	n := metadataSize - head.Len() - len(tail) - prefix
	pieces := make([]byte, n-n%sha1.Size)
	var seed [32]byte
	binary.LittleEndian.PutUint64(seed[:], uint64(i))
	_, _ = rand.NewChaCha8(seed).Read(pieces)
	return []byte(head.String() + bstr(string(pieces)) + tail)
}

// bstr is a bencoded string.
func bstr(s string) string {
	return fmt.Sprintf("%d:%s", len(s), s)
}
