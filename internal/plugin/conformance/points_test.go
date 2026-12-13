// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package conformance

import (
	"context"
	"crypto/sha1"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// memory fakes implementing each extension point in the simplest correct way.

type okTester struct{}

func (okTester) Test(context.Context) error { return nil }

type memIndexer struct{ okTester }

func (memIndexer) Caps(context.Context) (plugin.Caps, error) {
	return plugin.Caps{Modes: []domain.SearchMode{domain.SearchText}}, nil
}

func (memIndexer) Search(context.Context, domain.SearchRequest) ([]domain.Release, error) {
	return []domain.Release{{ID: "a", Title: "A", Protocol: domain.ProtoTorrent}}, nil
}

func (memIndexer) Feed(_ context.Context, _ domain.MediaKind, cursor string) ([]domain.Release, string, error) {
	if cursor != "" {
		return nil, cursor, nil
	}
	return []domain.Release{{ID: "a"}}, "c1", nil
}

func (memIndexer) Resolve(context.Context, domain.Release) (plugin.Payload, error) {
	return plugin.Payload{Kind: "magnet", URL: "magnet:?xt=urn:btih:x"}, nil
}

func TestIndexerCheck(t *testing.T) {
	Indexer(t, memIndexer{}, domain.SearchRequest{Kind: domain.KindMovie})
}

type memDownloader struct {
	okTester
	held map[string]bool
}

func (memDownloader) Protocols() []domain.Protocol { return []domain.Protocol{domain.ProtoTorrent} }

func (d memDownloader) Add(_ context.Context, r plugin.AddRequest) (string, error) {
	d.held[r.Payload.Name] = true
	return r.Payload.Name, nil
}

func (d memDownloader) List(context.Context, []string) ([]plugin.Snapshot, error) {
	var out []plugin.Snapshot
	for id := range d.held {
		out = append(out, plugin.Snapshot{DownloadID: id})
	}
	return out, nil
}

func (d memDownloader) Remove(_ context.Context, id string, _ bool) error {
	delete(d.held, id)
	return nil
}
func (memDownloader) Pause(context.Context, string) error                        { return nil }
func (memDownloader) Resume(context.Context, string) error                       { return nil }
func (memDownloader) SetPriority(context.Context, string, plugin.Priority) error { return nil }
func (memDownloader) EnsureCategory(context.Context, string, string) error       { return nil }

func TestDownloaderCheck(t *testing.T) {
	Downloader(t, memDownloader{held: map[string]bool{}}, plugin.AddRequest{Payload: plugin.Payload{Name: "h1"}, Category: "c"})
}

type memMetadata struct{ okTester }

func (memMetadata) SearchMovies(context.Context, string, int) ([]plugin.MovieRecord, error) {
	return []plugin.MovieRecord{{IDs: map[string]string{"tmdb": "1"}, Title: "M", Year: 2000}}, nil
}

func (memMetadata) Movie(context.Context, map[string]string) (plugin.MovieRecord, error) {
	return plugin.MovieRecord{Title: "M", Year: 2000}, nil
}

func TestMetadataCheck(t *testing.T) { Metadata(t, memMetadata{}, "m", 2000) }

type memMediaServer struct{ okTester }

func (memMediaServer) RefreshPaths(context.Context, []string) error { return nil }

func TestMediaServerCheck(t *testing.T) { MediaServer(t, memMediaServer{}, []string{"/x"}) }

type memNotifier struct{ okTester }

func (memNotifier) Schemes() []string { return []string{"ntfy"} }
func (memNotifier) Send(context.Context, domain.Event, plugin.Message) error {
	return nil
}

func TestNotifierCheck(t *testing.T) { Notifier(t, memNotifier{}, domain.Event{}, plugin.Message{}) }

func TestProblemListers(t *testing.T) {
	if p := releaseProblems([]domain.Release{{ID: "a", Title: "t", Protocol: "p"}}); len(p) != 0 {
		t.Errorf("clean releases flagged: %v", p)
	}
	p := strings.Join(releaseProblems([]domain.Release{{ID: "a"}, {ID: "a", Title: "t", Protocol: "p"}, {ID: "a", Title: "t", Protocol: "p"}}), "|")
	if !strings.Contains(p, "incomplete release a") || !strings.Contains(p, "duplicate release id a") {
		t.Errorf("%s", p)
	}
	if got := schemeProblems(nil); len(got) != 1 {
		t.Errorf("no schemes: %v", got)
	}
	if got := schemeProblems([]string{"ntfy", "Pushover", ""}); len(got) != 2 {
		t.Errorf("bad schemes: %v", got)
	}
	if got := schemeProblems([]string{"ntfy"}); len(got) != 0 {
		t.Errorf("good scheme flagged: %v", got)
	}
}

// archiveInfo is a canonical info dictionary with every bencode type.
const archiveInfo = "d5:filesld6:lengthi5e4:pathl1:x1:yeee4:name1:x12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaae"

var archiveTorrent = []byte("d8:announce3:foo4:info" + archiveInfo + "e")

func archiveHash() string {
	sum := sha1.Sum([]byte(archiveInfo))
	return hex.EncodeToString(sum[:])
}

// memArchiver reports every held torrent with the same lifecycle fields and
// export answer.
type memArchiver struct {
	memDownloader
	state  domain.DownloadState
	phase  plugin.SeedPhase
	magnet string
	bytes  []byte
	err    error
}

func (a memArchiver) List(context.Context, []string) ([]plugin.Snapshot, error) {
	var out []plugin.Snapshot
	for id := range a.held {
		out = append(out, plugin.Snapshot{DownloadID: id, State: a.state, SeedPhase: a.phase, Magnet: a.magnet})
	}
	return out, nil
}

func (a memArchiver) ExportTorrent(context.Context, string) ([]byte, error) { return a.bytes, a.err }

func TestDownloaderCheckReadsTheArchiveFields(t *testing.T) {
	hash := archiveHash()
	raw, _ := hex.DecodeString(hash)
	magnet := "magnet:?xt=urn:btih:" + hash + "&dn=x"
	done := func(magnet string, b []byte, err error) memArchiver {
		return memArchiver{state: domain.StateCompleted, phase: plugin.SeedStopped, magnet: magnet, bytes: b, err: err}
	}
	cases := []struct {
		name string
		id   string
		a    memArchiver
		want string // a problem containing this; "" = passes
	}{
		{"finished, exported", hash, done(magnet, archiveTorrent, nil), ""},
		{"finished, upper-case id", strings.ToUpper(hash), done(magnet, archiveTorrent, nil), ""},
		{"finished, upper-case magnet", hash, done("magnet:?xt=URN:BTIH:"+strings.ToUpper(hash), archiveTorrent, nil), ""},
		{"finished, base32 magnet", hash, done("magnet:?dn=x&xt=urn:btih:"+base32.StdEncoding.EncodeToString(raw), archiveTorrent, nil), ""},
		{"finished, no metadata yet", hash, done(magnet, nil, nil), ""},
		{"finished, client cannot export", hash, done(magnet, nil, fmt.Errorf("old client: %w", plugin.ErrUnsupported)), ""},
		{"finished, export fails", hash, done(magnet, nil, errors.New("boom")), "ExportTorrent " + hash + ": boom"},
		{"finished, bytes of another torrent", hash, done(magnet, []byte("d4:info"+archiveInfo[:len(archiveInfo)-1]+"1:zi1ee"+"e"), nil), "returned the torrent"},
		{"finished, bytes no torrent", hash, done(magnet, []byte("<html>"), nil), "returned the torrent \"\""},
		{"finished, bytes without info", hash, done(magnet, []byte("d4:name1:xe"), nil), "returned the torrent \"\""},
		{"finished, no magnet", hash, done("", archiveTorrent, nil), "magnet"},
		{"finished, magnet of another torrent", hash, done("magnet:?xt=urn:btih:"+strings.Repeat("0", 40), archiveTorrent, nil), "magnet"},
		{"finished, not a magnet", hash, done("http://x/?xt=urn:btih:"+hash, archiveTorrent, nil), "magnet"},
		{"finished, unparsable magnet", hash, done("%zz", archiveTorrent, nil), "magnet"},
		{"finished, no btih", hash, done("magnet:?xt=urn:sha1:"+hash, archiveTorrent, nil), "magnet"},
		{"finished, bad hex", hash, done("magnet:?xt=urn:btih:"+strings.Repeat("g", 40), archiveTorrent, nil), "magnet"},
		{"finished, bad base32", hash, done("magnet:?xt=urn:btih:"+strings.Repeat("1", 32), archiveTorrent, nil), "magnet"},
		{"finished, short hash", hash, done("magnet:?xt=urn:btih:"+hash[:39], archiveTorrent, nil), "magnet"},
		{"unfinished, no phase", hash, memArchiver{state: domain.StateDownloading, err: errors.New("not asked")}, ""},
		{"unfinished, seeding", hash, memArchiver{state: domain.StateDownloading, phase: plugin.SeedActive}, "seed phase"},
	}
	for _, tc := range cases {
		tc.a.memDownloader = memDownloader{held: map[string]bool{}}
		got := Run(tc.name, func(t T) {
			Downloader(t, tc.a, plugin.AddRequest{Payload: plugin.Payload{Name: tc.id}, Category: "c"})
		})
		p := strings.Join(got.Problems, "|")
		if tc.want == "" && !got.Passed || tc.want != "" && !strings.Contains(p, tc.want) {
			t.Errorf("%s: problems %q, want %q", tc.name, p, tc.want)
		}
	}
}

// removeRecorder notes the deleteFiles flag Remove was given.
type removeRecorder struct {
	memDownloader
	deleteFiles *bool
}

func (d removeRecorder) Remove(ctx context.Context, id string, deleteFiles bool) error {
	*d.deleteFiles = deleteFiles
	return d.memDownloader.Remove(ctx, id, deleteFiles)
}

// dataKeeper is a client that cannot delete a download's files.
type dataKeeper struct{ removeRecorder }

func (dataKeeper) KeepsDataOnRemove() bool { return true }

func TestDownloaderCheckRemovesWithDataUnlessTheClientKeepsIt(t *testing.T) {
	add := plugin.AddRequest{Payload: plugin.Payload{Name: "h1"}, Category: "c"}
	var deleted bool
	Downloader(t, removeRecorder{memDownloader{held: map[string]bool{}}, &deleted}, add)
	if !deleted {
		t.Error("a client that can delete files is asked to")
	}
	Downloader(t, dataKeeper{removeRecorder{memDownloader{held: map[string]bool{}}, &deleted}}, add)
	if deleted {
		t.Error("a client that keeps data is asked to remove without it")
	}
}
