// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

var (
	t0      = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	errBoom = errors.New("boom")
)

// plainClient is a download client without the lifecycle capabilities.
type plainClient struct {
	mu      sync.Mutex
	snaps   []plugin.Snapshot
	listErr error
	lists   int
	removed []string // "<hash>:<deleteFiles>"
	rmErr   error
	// onRemove simulates the client's own deletion of a torrent's files.
	onRemove func(hash string, deleteFiles bool)
	added    []plugin.AddRequest
	addErr   error
}

func (c *plainClient) Test(context.Context) error   { return nil }
func (c *plainClient) Protocols() []domain.Protocol { return []domain.Protocol{domain.ProtoTorrent} }
func (c *plainClient) Add(_ context.Context, req plugin.AddRequest) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.added = append(c.added, req)
	return "", c.addErr
}
func (c *plainClient) Pause(context.Context, string) error                  { return nil }
func (c *plainClient) Resume(context.Context, string) error                 { return nil }
func (c *plainClient) EnsureCategory(context.Context, string, string) error { return nil }
func (c *plainClient) SetPriority(context.Context, string, plugin.Priority) error {
	return nil
}

func (c *plainClient) List(context.Context, []string) ([]plugin.Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lists++
	return slices.Clone(c.snaps), c.listErr
}

func (c *plainClient) Remove(_ context.Context, id string, deleteFiles bool) error {
	c.mu.Lock()
	c.removed = append(c.removed, fmt.Sprintf("%s:%v", id, deleteFiles))
	c.snaps = slices.DeleteFunc(c.snaps, func(s plugin.Snapshot) bool { return strings.EqualFold(s.DownloadID, id) })
	on, err := c.onRemove, c.rmErr
	c.mu.Unlock()
	if on != nil && err == nil {
		on(id, deleteFiles)
	}
	return err
}

// archClient is a client with every lifecycle capability.
type archClient struct {
	*plainClient
	exports   map[string][]byte
	exportErr map[string]error
	exported  []string
	files     map[string][]plugin.FileEntry
	setup     plugin.ClientSetup
}

func (c *archClient) ExportTorrent(_ context.Context, id string) ([]byte, error) {
	c.exported = append(c.exported, id)
	return c.exports[id], c.exportErr[id]
}

func (c *archClient) Files(_ context.Context, id string) ([]plugin.FileEntry, error) {
	return c.files[id], nil
}

func (c *archClient) Setup(context.Context) (plugin.ClientSetup, error) { return c.setup, nil }

// fakeQueue plays the queue's removal contract: it asks the keeper's
// Prepare, tells the client, asks Finish and records the removal.
type fakeQueue struct {
	e          *env
	untracked  []string
	untrackErr error
	removeErr  error
	grabs      []queue.GrabRequest
	grabErr    error
}

func (q *fakeQueue) RemoveAs(ctx context.Context, id int64, actor domain.Actor, reason, cause string, o queue.RemoveOptions) error {
	st := q.e.st.Queue()
	d, _, err := st.Download(ctx, id)
	if err != nil || d.State == domain.StateRemoved {
		return err
	}
	switch {
	case q.removeErr != nil:
		return q.removeErr
	case actor == domain.ActorAutomation && d.OnHold():
		return queue.ErrHeld
	}
	if err := q.e.modes.CheckActive(d.Kind); err != nil {
		return err
	}
	handled, clientDeletes, err := q.e.svc.Prepare(ctx, d, actor)
	if err != nil {
		return err
	}
	if !handled {
		clientDeletes = o.DeleteFiles
	}
	if err := q.e.client.Remove(ctx, d.DownloadID, clientDeletes); err != nil {
		return err
	}
	var removed, kept int
	if handled {
		removed, kept, _ = q.e.svc.Finish(ctx, d)
	}
	d.State, d.StatusReason = domain.StateRemoved, reason
	if err := st.Save(ctx, d); err != nil {
		return err
	}
	_, err = q.e.rec.Publish(domain.Event{Type: domain.EvDownloadRemoved, Actor: string(actor), OccurredAt: q.e.now,
		Data: domain.DownloadEventData{DownloadID: d.ID, Reason: reason, Cause: cause, FilesDeleted: removed > 0 || clientDeletes,
			FilesRemoved: removed, FilesKept: kept}})
	return err
}

func (q *fakeQueue) RemoveUntracked(ctx context.Context, client domain.ObjectKey, id string, deleteFiles bool) error {
	if q.untrackErr != nil {
		return q.untrackErr
	}
	q.untracked = append(q.untracked, fmt.Sprintf("%s:%s:%v", client, id, deleteFiles))
	return q.e.client.Remove(ctx, id, deleteFiles)
}

// Grab records the request and the grab with its download, as the queue
// does once the client took the payload.
func (q *fakeQueue) Grab(ctx context.Context, req queue.GrabRequest) (domain.Grab, error) {
	q.grabs = append(q.grabs, req)
	if q.grabErr != nil {
		return domain.Grab{}, q.grabErr
	}
	refs := make([]domain.ItemRef, len(req.Items))
	links := make([]domain.DownloadLink, len(req.Items))
	for i, it := range req.Items {
		refs[i], links[i] = it.Ref, domain.DownloadLink{Item: it.Ref, Status: domain.LinkPending}
	}
	hash := strings.ToLower(req.Release.InfoHash)
	g, _, err := q.e.st.Queue().CreateGrab(ctx, domain.Grab{Kind: req.Kind, ItemRefs: refs, Release: req.Release,
		Origin: req.Origin, Downloader: req.Downloader, DownloadID: hash, SentAt: q.e.now},
		domain.Download{Downloader: req.Downloader, DownloadID: hash, Protocol: domain.ProtoTorrent, Kind: req.Kind,
			Title: req.Release.Title, State: domain.StateQueued, Links: links, AddedAt: q.e.now})
	return g, err
}

type fakeJobs struct{ ran []string }

func (j *fakeJobs) RunNow(name string) error { j.ran = append(j.ran, name); return nil }

// countingLimiter counts the bytes the comparison asked to read.
type countingLimiter struct{ n int64 }

func (l *countingLimiter) Wait(_ context.Context, n int64) error { l.n += n; return nil }

// env is a keeper on a temp store, with real files under a temp dir.
type env struct {
	t       *testing.T
	ctx     context.Context
	st      *store.Store
	rec     *testkit.Recorder
	client  *archClient
	q       *fakeQueue
	jobs    *fakeJobs
	lim     *countingLimiter
	cfg     config.TorrentLifecycle
	modes   domain.Modes
	now     time.Time
	logs    bytes.Buffer
	svc     *Service
	deps    Deps
	dir     string // temp root
	save    string // the client's save path
	library string // the library root
	plain   bool   // the client lacks the lifecycle capabilities
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	e := &env{t: t, ctx: context.Background(), st: testkit.Store(t), rec: &testkit.Recorder{}, jobs: &fakeJobs{},
		lim: &countingLimiter{}, cfg: DefaultConfig(), now: t0, dir: dir, save: filepath.Join(dir, "downloads"),
		library: filepath.Join(dir, "library")}
	e.client = &archClient{plainClient: &plainClient{}, exports: map[string][]byte{}, exportErr: map[string]error{},
		files: map[string][]plugin.FileEntry{}}
	e.client.onRemove = e.clientDeletes
	e.q = &fakeQueue{e: e}
	must(t, os.MkdirAll(e.save, 0o755))
	must(t, os.MkdirAll(e.library, 0o755))
	e.deps = Deps{Torrents: e.st.Torrents(), Library: e.st.Library(), Downloads: e.st.Queue(), Queue: e.q,
		Clients: e.clients, Config: func() config.TorrentLifecycle { return e.cfg }, Roots: func() []string { return []string{e.library} },
		Modes: func(k domain.MediaKind) domain.KindMode { return e.modes.Of(k) }, Importable: importable, Limiter: e.lim,
		BlockSize: 4 << 10, Blocks: 4, Jobs: e.jobs, Pub: e.rec, Now: func() time.Time { return e.now },
		Log: slog.New(slog.NewTextHandler(&e.logs, nil))}
	e.svc = New(e.deps)
	return e
}

// importable treats video files as media, everything else as extras.
func importable(rel string, _, _ int64) bool {
	return strings.HasSuffix(rel, ".mkv") || strings.HasSuffix(rel, ".flac")
}

func (e *env) clients() []queue.Downloader {
	if e.plain {
		return []queue.Downloader{{Key: "qb", Impl: e.client.plainClient}}
	}
	return []queue.Downloader{{Key: "qb", Impl: e.client}}
}

// clientDeletes deletes a torrent's files as a client does when it removes
// a torrent with its data.
func (e *env) clientDeletes(hash string, deleteFiles bool) {
	if !deleteFiles {
		return
	}
	for _, f := range e.client.files[strings.ToLower(hash)] {
		_ = os.Remove(filepath.Join(e.save, f.Path))
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// hashOf is a 40-character hex hash from a short name.
func hashOf(name string) string {
	return fmt.Sprintf("%040x", []byte(name))[:40]
}

// torrent is one torrent in the fake client, with its files on disk.
type torrent struct {
	name  string
	hash  string
	files []lifecycle.File
}

// addTorrent lists a torrent in the client with phase-giving fields, writes
// its files and exports its metadata.
func (e *env) addTorrent(name string, seed plugin.SeedPhase, files map[string]string) torrent {
	e.t.Helper()
	tr := torrent{name: name, hash: hashOf(name)}
	var entries []plugin.FileEntry
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		e.write(filepath.Join(e.save, rel), files[rel])
		tr.files = append(tr.files, lifecycle.File{Path: rel, Size: int64(len(files[rel]))})
		entries = append(entries, plugin.FileEntry{Path: rel, Size: int64(len(files[rel]))})
	}
	e.client.files[tr.hash] = entries
	e.client.exports[tr.hash] = metainfo(tr.files)
	done := t0.Add(-72 * time.Hour)
	e.client.snaps = append(e.client.snaps, plugin.Snapshot{DownloadID: tr.hash, Name: name, Category: "movies",
		State: domain.StateCompleted, SavePath: e.save, Size: 100, SeedPhase: seed, CompletedOn: &done,
		Magnet: "magnet:?xt=urn:btih:" + tr.hash + "&dn=" + name + "&tr=http%3A%2F%2Ftracker.example%3A80%2Fsecret%2Fannounce"})
	return tr
}

// metainfo encodes a multi-file .torrent for files below one root folder.
func metainfo(files []lifecycle.File) []byte {
	if len(files) == 0 {
		return nil
	}
	var b strings.Builder
	root := strings.Split(files[0].Path, "/")[0]
	const announce = "http://tracker.example/announce"
	fmt.Fprintf(&b, "d8:announce%d:%s4:infod5:filesl", len(announce), announce)
	for _, f := range files {
		fmt.Fprintf(&b, "d6:lengthi%de4:pathl", f.Size)
		for _, part := range strings.Split(f.Path, "/")[1:] {
			fmt.Fprintf(&b, "%d:%s", len(part), part)
		}
		b.WriteString("ee")
	}
	fmt.Fprintf(&b, "e4:name%d:%see", len(root), root)
	return []byte(b.String())
}

func (e *env) write(path, content string) {
	e.t.Helper()
	must(e.t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(e.t, os.WriteFile(path, []byte(content), 0o644))
}

// download records a lootarr download of a torrent in a state.
func (e *env) download(tr torrent, state domain.DownloadState, kind domain.MediaKind) store.StoredDownload {
	e.t.Helper()
	return e.downloadAt(tr, state, kind, t0.Add(-96*time.Hour))
}

// downloadAt records a lootarr download of a torrent grabbed at a time.
func (e *env) downloadAt(tr torrent, state domain.DownloadState, kind domain.MediaKind, at time.Time) store.StoredDownload {
	e.t.Helper()
	item := domain.ItemRef{Kind: kind, ID: 7}
	_, d, err := e.st.Queue().CreateGrab(e.ctx, domain.Grab{Kind: kind, ItemRefs: []domain.ItemRef{item},
		Release:    domain.Release{Title: tr.name, InfoHash: tr.hash, DownloadURL: "magnet:?xt=urn:btih:" + tr.hash},
		Downloader: "qb", DownloadID: tr.hash, SentAt: at},
		domain.Download{Downloader: "qb", DownloadID: tr.hash, Protocol: domain.ProtoTorrent, Kind: kind, Title: tr.name,
			State: domain.StateQueued, Category: "movies", AddedAt: at,
			Links: []domain.DownloadLink{{Item: item, Status: domain.LinkImported}}})
	must(e.t, err)
	d.State = state
	must(e.t, e.st.Queue().Save(e.ctx, d))
	return d
}

// libraryFile writes a library file and records it, imported from the
// torrent file src of download dl (0 = no import record).
func (e *env) libraryFile(rel, content string, dl int64, src string) domain.LibraryFile {
	e.t.Helper()
	path := filepath.Join(e.library, rel)
	e.write(path, content)
	return e.recordLibrary(path, int64(len(content)), dl, src)
}

// hardlink makes the library file rel a hardlink of the torrent file src.
func (e *env) hardlink(rel string, dl int64, src string) domain.LibraryFile {
	e.t.Helper()
	path := filepath.Join(e.library, rel)
	must(e.t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(e.t, os.Link(filepath.Join(e.save, src), path))
	info, err := os.Stat(path)
	must(e.t, err)
	return e.recordLibrary(path, info.Size(), dl, src)
}

func (e *env) recordLibrary(path string, size, dl int64, src string) domain.LibraryFile {
	e.t.Helper()
	f, err := e.st.Library().SaveFile(e.ctx, domain.LibraryFile{Item: domain.ItemRef{Kind: domain.KindMovie, ID: 7},
		Path: path, Size: size})
	must(e.t, err)
	if dl != 0 {
		must(e.t, e.st.Library().RecordImport(e.ctx, dl, filepath.Join(e.save, src), path, f.ID))
	}
	return f
}

func (e *env) sync() {
	e.t.Helper()
	must(e.t, e.svc.Sync(e.ctx))
}

// record is the archive's record of a torrent on the fake client.
func (e *env) record(tr torrent) store.TorrentRecord {
	e.t.Helper()
	recs, err := e.st.Torrents().ByHash(e.ctx, tr.hash)
	must(e.t, err)
	if len(recs) != 1 {
		e.t.Fatalf("records of %s: %d", tr.name, len(recs))
	}
	return recs[0]
}

func (e *env) exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// libraryState is the count, sizes and inodes of the library's files.
func (e *env) libraryState() string {
	e.t.Helper()
	var out []string
	must(e.t, filepath.WalkDir(e.library, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := os.Stat(path)
		if err == nil {
			out = append(out, fmt.Sprintf("%s:%d:%d", path, info.Size(), inode(info)))
		}
		return err
	}))
	return strings.Join(out, "\n")
}
