// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/jrand0m/lootarr/internal/daywindow"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/guard"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// The peer downloader is a download client for the queue: a payload names
// a unit of an item on a peer, each one becomes a persisted job that
// fetches the unit into its own folder under the staging directory, and
// the queue polls, imports and removes it like any other download. Jobs
// survive a restart; a stalled job runs again on the next poll. It is the
// only writer of the transfer jobs.

// PayloadKind is the payload kind of a unit on a peer.
const PayloadKind = "peer"

// Repo keeps the transfer jobs.
type Repo interface {
	PutTransfer(ctx context.Context, t store.FedTransfer) error
	TransferByClient(ctx context.Context, clientID string) (store.FedTransfer, bool, error)
	TransfersIn(ctx context.Context, states ...string) ([]store.FedTransfer, error)
	SetTransferProgress(ctx context.Context, clientID string, p store.FedProgress) error
	DeleteTransfer(ctx context.Context, clientID string) error
}

// Peer is how to read from one peer and how fast.
type Peer struct {
	Open   func(item, unit string) Source
	Rate   int64 // bytes per second; 0 = unlimited
	Window daywindow.Window
}

// DownloaderConfig is what a downloader runs on.
type DownloaderConfig struct {
	Repo Repo
	Dir  string // staging directory; each job gets a folder below it
	Peer func(id string) (Peer, error)
	// Clock paces transfers; nil is the system clock.
	Clock Clock
	// Health hears why the downloader refuses to run (nil when it runs).
	Health func(error)
	// Staging opens a job's folder; nil writes to disk.
	Staging func(folder string) Staging
	// MaxRunning is the most jobs running at once; nil or 0 runs every job.
	MaxRunning func() int
	// Free reports the free bytes of the staging folder's file system; nil
	// starts jobs without checking.
	Free func() (int64, error)
	// Away says why the staging folder is away for now (nil: it is there);
	// jobs wait until it is back.
	Away func() error
}

// Downloader is the peer download client.
type Downloader struct {
	c DownloaderConfig

	mu      sync.Mutex
	life    context.Context
	stop    context.CancelFunc
	running map[string]context.CancelFunc
	refused error // why it does not run; nil while it runs
	wg      sync.WaitGroup
}

var allStates = []string{string(StateQueued), string(StateDownloading), string(StateStalled), string(StateCompleted), string(StateFailed)}

// NewDownloader builds a stopped downloader.
func NewDownloader(c DownloaderConfig) *Downloader {
	if c.Clock == nil {
		c.Clock = SystemClock{}
	}
	if c.Staging == nil {
		c.Staging = func(folder string) Staging { return NewDirStaging(folder) }
	}
	if c.Away == nil {
		c.Away = func() error { return nil }
	}
	return &Downloader{c: c, running: map[string]context.CancelFunc{}}
}

// Start resumes every job that has not finished.
func (d *Downloader) Start(ctx context.Context) error {
	d.mu.Lock()
	d.life, d.stop = context.WithCancel(context.WithoutCancel(ctx))
	d.mu.Unlock()
	jobs, err := d.c.Repo.TransfersIn(ctx, string(StateQueued), string(StateDownloading), string(StateStalled))
	for _, t := range jobs {
		d.run(t)
	}
	return err
}

// Stop interrupts the running jobs; their progress stays on disk.
func (d *Downloader) Stop() {
	d.mu.Lock()
	if d.stop != nil {
		d.stop()
	}
	d.mu.Unlock()
	d.wg.Wait()
}

// Wait returns when no job is running.
func (d *Downloader) Wait() { d.wg.Wait() }

// run starts a job unless it runs already, the downloader is stopped or
// the running jobs reached the cap (it stays queued), and while the staging
// folder is away. A job that ends
// completed or failed frees its slot for the oldest queued job.
func (d *Downloader) run(t store.FedTransfer) {
	if d.c.Away() != nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.running[t.ClientID]; ok || d.life == nil || d.life.Err() != nil || d.refused != nil || d.full() {
		return
	}
	ctx, cancel := context.WithCancel(d.life)
	d.running[t.ClientID] = cancel
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		ended := d.transfer(ctx, t)
		d.mu.Lock()
		delete(d.running, t.ClientID)
		d.mu.Unlock()
		cancel()
		if ended == StateCompleted || ended == StateFailed {
			d.resumeQueued(ctx)
		}
	}()
}

// full reports whether the running jobs reached the cap (lock held).
func (d *Downloader) full() bool {
	return d.c.MaxRunning != nil && d.c.MaxRunning() > 0 && len(d.running) >= d.c.MaxRunning()
}

// resumeQueued runs the queued jobs, oldest first, up to the cap.
func (d *Downloader) resumeQueued(ctx context.Context) {
	jobs, _ := d.c.Repo.TransfersIn(context.WithoutCancel(ctx), string(StateQueued))
	for _, t := range jobs {
		d.run(t)
	}
}

// transfer runs one job and returns the state it last reported.
func (d *Downloader) transfer(ctx context.Context, t store.FedTransfer) State {
	sink := &jobSink{repo: d.c.Repo, row: t, clock: d.c.Clock}
	p, err := d.c.Peer(t.Peer)
	if err != nil {
		sink.Report(ctx, Status{State: StateStalled, Reason: err.Error()})
		return sink.last
	}
	_ = Transfer{Source: p.Open(t.ItemKey, t.Unit), Staging: d.c.Staging(t.Folder), Sink: sink, Clock: d.c.Clock,
		Limit: NewBucket(p.Rate, d.c.Clock), Window: p.Window, Free: d.c.Free}.Run(ctx)
	return sink.last
}

// jobSink stores a job's progress, and its manifest when it changes.
type jobSink struct {
	repo  Repo
	row   store.FedTransfer
	clock Clock
	last  State
}

func (s *jobSink) Report(ctx context.Context, st Status) {
	s.last = st.State
	if st.Manifest.ETag != "" && !strings.Contains(s.row.Manifest, st.Manifest.ETag) {
		man, _ := json.Marshal(st.Manifest)
		s.row.Manifest, s.row.Size, s.row.UpdatedAt = string(man), st.Manifest.Size(), s.clock.Now()
		_ = s.repo.PutTransfer(ctx, s.row)
	}
	_ = s.repo.SetTransferProgress(ctx, s.row.ClientID, store.FedProgress{State: string(st.State), Done: st.Done,
		Attempts: st.Attempts, Error: st.Reason, At: s.clock.Now()})
}

// unitJob is what a payload asks for.
type unitJob struct {
	peer, item, unit string
	replaces         int64
}

// PeerURL is the payload address of a unit on a peer; replaces names a
// stalled download the transfer stands in for (0 = none).
func PeerURL(peer, item, unit string, replaces int64) string {
	u := "peer:" + peer + "/" + item + "/" + unit
	if replaces != 0 {
		u += "?" + url.Values{"replaces": {strconv.FormatInt(replaces, 10)}}.Encode()
	}
	return u
}

func parsePeerURL(raw string) (unitJob, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "peer" {
		return unitJob{}, fmt.Errorf("not a peer address: %q", raw)
	}
	parts := strings.SplitN(u.Opaque, "/", 3)
	if len(parts) != 3 {
		return unitJob{}, fmt.Errorf("peer address %q names no item", raw)
	}
	if _, err := crdt.ParseItemKey(parts[1]); err != nil {
		return unitJob{}, err
	}
	if _, err := crdt.ParseHintKey(parts[2], "any"); err != nil {
		return unitJob{}, err
	}
	replaces, _ := strconv.ParseInt(u.Query().Get("replaces"), 10, 64)
	return unitJob{peer: parts[0], item: parts[1], unit: parts[2], replaces: replaces}, nil
}

// clientID names a job: one per unit and peer.
func clientID(j unitJob) string { return JobID(j.peer, j.item, j.unit) }

// JobID is the download id of the job fetching unit of item from peer.
func JobID(peer, item, unit string) string {
	h := sha256.Sum256([]byte(peer + "\x00" + item + "\x00" + unit))
	return "peer-" + hex.EncodeToString(h[:8])
}

// Test fails while the downloader refuses to run.
func (d *Downloader) Test(context.Context) error {
	return guard.Read(&d.mu, func() error { return d.refused })
}

// Protocols is the peer protocol.
func (d *Downloader) Protocols() []domain.Protocol { return []domain.Protocol{domain.ProtoPeer} }

// Add stores a job for the payload's unit and starts it.
func (d *Downloader) Add(ctx context.Context, req plugin.AddRequest) (string, error) {
	if err := d.Test(ctx); err != nil {
		return "", err
	}
	if req.Payload.Kind != PayloadKind {
		return "", fmt.Errorf("%w: payload kind %q", plugin.ErrUnsupported, req.Payload.Kind)
	}
	j, err := parsePeerURL(req.Payload.URL)
	if err != nil {
		return "", err
	}
	if _, err := d.c.Peer(j.peer); err != nil {
		return "", err
	}
	id, now := clientID(j), d.c.Clock.Now()
	t := store.FedTransfer{ClientID: id, ItemKey: j.item, Unit: j.unit, Peer: j.peer, Category: req.Category,
		Folder: filepath.Join(d.c.Dir, id), State: string(StateQueued), Replaces: j.replaces, CreatedAt: now, UpdatedAt: now}
	if err := d.c.Repo.PutTransfer(ctx, t); err != nil {
		return "", err
	}
	d.run(t)
	return id, nil
}

// List reports the jobs of the categories; waiting ones run again: those
// interrupted while the staging folder was away, then queued, then stalled.
// While it is away the running ones are stopped.
func (d *Downloader) List(ctx context.Context, categories []string) ([]plugin.Snapshot, error) {
	if d.c.Away() != nil {
		d.stopJobs()
	}
	jobs, err := d.c.Repo.TransfersIn(ctx, allStates...)
	var out []plugin.Snapshot
	var waiting [3][]store.FedTransfer
	for _, t := range jobs {
		if !slices.Contains(categories, t.Category) {
			continue
		}
		if i := slices.Index([]string{string(StateDownloading), string(StateQueued), string(StateStalled)}, t.State); i >= 0 {
			waiting[i] = append(waiting[i], t)
		}
		out = append(out, d.snapshot(t))
	}
	for _, t := range slices.Concat(waiting[:]...) {
		d.run(t)
	}
	return out, err
}

var queueStates = map[string]domain.DownloadState{
	string(StateQueued): domain.StateQueued, string(StateDownloading): domain.StateDownloading,
	string(StateStalled): domain.StateStalled, string(StateCompleted): domain.StateCompleted, string(StateFailed): domain.StateFailed,
}

func (d *Downloader) snapshot(t store.FedTransfer) plugin.Snapshot {
	s := plugin.Snapshot{DownloadID: t.ClientID, Name: t.ItemKey + " " + t.Unit, Category: t.Category, State: queueStates[t.State],
		Size: t.Size, Downloaded: t.Done, SavePath: d.c.Dir, ContentPath: t.Folder, Error: t.Error}
	if t.Size > 0 {
		s.Progress = float64(t.Done) / float64(t.Size)
	}
	at := t.UpdatedAt
	s.LastActivityAt = &at
	return s
}

// Files lists a job's files from its manifest.
func (d *Downloader) Files(ctx context.Context, id string) ([]plugin.FileEntry, error) {
	t, err := d.job(ctx, id)
	if err != nil {
		return nil, err
	}
	var m Manifest
	_ = json.Unmarshal([]byte(t.Manifest), &m)
	out := make([]plugin.FileEntry, 0, len(m.Files))
	for _, f := range m.Files {
		out = append(out, plugin.FileEntry{Path: f.Name, Size: f.Size})
	}
	return out, nil
}

func (d *Downloader) job(ctx context.Context, id string) (store.FedTransfer, error) {
	t, ok, err := d.c.Repo.TransferByClient(ctx, id)
	if err == nil && !ok {
		err = fmt.Errorf("peer download %s not found", id)
	}
	return t, err
}

// Remove stops a job and deletes its staging folder and its record; it
// never touches anything else.
func (d *Downloader) Remove(ctx context.Context, id string, _ bool) error {
	t, err := d.job(ctx, id)
	if err != nil {
		return err
	}
	d.cancel(id)
	if filepath.Dir(t.Folder) == filepath.Clean(d.c.Dir) {
		if err := os.RemoveAll(t.Folder); err != nil {
			return err
		}
	}
	return d.c.Repo.DeleteTransfer(ctx, id)
}

func (d *Downloader) cancel(id string) {
	d.mu.Lock()
	cancel := d.running[id]
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	d.wg.Wait()
}

// Pause, Resume and SetPriority have nothing to do: a job runs until it
// ends and the next poll resumes a stalled one.
func (d *Downloader) Pause(context.Context, string) error                        { return nil }
func (d *Downloader) Resume(context.Context, string) error                       { return nil }
func (d *Downloader) SetPriority(context.Context, string, plugin.Priority) error { return nil }

// EnsureCategory needs no setup.
func (d *Downloader) EnsureCategory(context.Context, string, string) error { return nil }

// CheckSavePaths refuses to run while the staging directory lies inside a
// folder another download client saves to (it could import or remove the
// partial files), and runs again once it does not.
func (d *Downloader) CheckSavePaths(paths []string) error {
	var err error
	for _, p := range paths {
		if p != "" && within(p, d.c.Dir) {
			err = fmt.Errorf("the peer staging folder %s lies inside the download folder %s; move it elsewhere", d.c.Dir, p)
			break
		}
	}
	guard.Do(&d.mu, func() { d.refused = err })
	if err != nil {
		d.stopJobs()
	}
	if d.c.Health != nil {
		d.c.Health(err)
	}
	return err
}

func (d *Downloader) stopJobs() {
	d.mu.Lock()
	for _, cancel := range d.running {
		cancel()
	}
	d.mu.Unlock()
}

// within reports whether path is dir or lies below it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

var _ interface {
	plugin.Downloader
	plugin.FileLister
} = (*Downloader)(nil)
