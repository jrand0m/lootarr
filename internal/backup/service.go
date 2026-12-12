// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/store"
)

// Errors the service answers with.
var (
	ErrRunning           = errors.New("a backup is already running")
	ErrInsufficientSpace = errors.New("not enough free space for a backup")
	ErrNotFound          = errors.New("no such backup")
	ErrRestorePending    = errors.New("this backup is marked for restore")
	ErrNotRestorable     = errors.New("a copy made before a migration cannot be restored")
	ErrNoRestore         = errors.New("no restore is marked")
)

// ScheduleRef is the health entry of backups.
var ScheduleRef = domain.IntegrationRef{Type: "backup", Key: "schedule"}

// CommandKept is how long a finished backup command is still shown.
const CommandKept = 10 * time.Minute

// Publisher publishes events.
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// Health records the backup health entry.
type Health interface {
	OK(ref domain.IntegrationRef)
	Fail(ref domain.IntegrationRef, class, msg string)
}

// Options configure a Service.
type Options struct {
	DataDir   string
	Snapshot  func(ctx context.Context, dst string) error // a consistent copy of the database to dst
	Bus       Publisher
	Health    Health
	Log       *slog.Logger
	Version   string
	FreeSpace func(path string) int64
	Now       func() time.Time
	Every     time.Duration // progress reports at most this often; 0 = every second
	Keep      int           // scheduled archives kept
	Interval  time.Duration // how often the schedule runs; 0 = off
	Source    string        // the config source the schedule comes from
	NextRun   func() *time.Time
}

// Service writes, lists and removes archives and marks restores. It is the
// one writer of the backups folder while the server runs, and runs one
// backup at a time.
type Service struct {
	o   Options
	dir string

	mu      sync.Mutex
	command *domain.CommandState
	cache   map[string]cachedManifest
}

type cachedManifest struct {
	size  int64
	mtime time.Time
	m     *Manifest
}

// New prepares the backups folder, removing files a killed backup left
// half-written (each removal is logged).
func New(o Options) *Service {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	o.Every = cmp.Or(o.Every, time.Second)
	if o.FreeSpace == nil {
		o.FreeSpace = func(string) int64 { return 1 << 62 }
	}
	s := &Service{o: o, dir: filepath.Join(o.DataDir, store.BackupsDir), cache: map[string]cachedManifest{}}
	s.removeStale()
	return s
}

func (s *Service) removeStale() {
	entries, _ := os.ReadDir(s.dir) // a missing folder has nothing stale
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), PartialSuffix) || strings.HasPrefix(e.Name(), snapshotPrefix) {
			if os.Remove(filepath.Join(s.dir, e.Name())) == nil {
				s.o.Log.Info("stale partial backup removed", "file", e.Name())
			}
		}
	}
}

// Dir is the backups folder.
func (s *Service) Dir() string { return s.dir }

// List returns the archives, newest first.
func (s *Service) List(_ context.Context) ([]Archive, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Archive{}, nil
	}
	if err != nil {
		return nil, err
	}
	pending := s.pendingArchive()
	out := []Archive{}
	for _, e := range entries {
		if a, ok := s.describe(e); ok {
			a.PendingRestore = a.Name == pending
			out = append(out, a)
		}
	}
	NewestFirst(out)
	return out, nil
}

func (s *Service) pendingArchive() string {
	r, ok, _ := ReadRecord(s.o.DataDir)
	if !ok || r.State != Pending {
		return ""
	}
	return r.Archive
}

func (s *Service) describe(e os.DirEntry) (Archive, bool) {
	n, ok := Parse(e.Name())
	info, err := e.Info()
	if !ok || err != nil || !info.Mode().IsRegular() {
		return Archive{}, false
	}
	a := Archive{Name: n.File, Kind: n.Kind, CreatedAt: n.At, SizeBytes: info.Size(), SchemaVersion: n.SchemaVersion,
		Restorable: n.Kind.Restorable()}
	if m := s.manifest(n, info); m != nil {
		a.CreatedAt, a.LootarrVersion, a.SchemaVersion = m.CreatedAt, m.LootarrVersion, m.SchemaVersion
	}
	return a, true
}

// manifest reads an archive's manifest once per name, size and time.
func (s *Service) manifest(n Name, info os.FileInfo) *Manifest {
	if !n.Kind.Restorable() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.cache[n.File]; ok && c.size == info.Size() && c.mtime.Equal(info.ModTime()) {
		return c.m
	}
	m, err := ReadManifest(filepath.Join(s.dir, n.File))
	c := cachedManifest{size: info.Size(), mtime: info.ModTime()}
	if err == nil {
		c.m = &m
	}
	s.cache[n.File] = c
	return c.m
}

// Command is the running backup, or the last one for CommandKept after it
// ended.
func (s *Service) Command() *domain.CommandState {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.command
	if c == nil || (c.Finished() && s.o.Now().Sub(*c.FinishedAt) > CommandKept) {
		return nil
	}
	cp := *c
	return &cp
}

// Start begins a backup in the background and returns its first state.
func (s *Service) Start(kind Kind, by string) (domain.CommandState, error) {
	c, err := s.begin()
	if err != nil {
		return domain.CommandState{}, err
	}
	if err := s.writer(by).checkSpace(); err != nil {
		s.failed(kind, by, err)
		return domain.CommandState{}, err
	}
	go func() { _, _ = s.run(context.Background(), c, kind, by) }()
	return *c, nil
}

// Run writes a backup and waits for it.
func (s *Service) Run(ctx context.Context, kind Kind, by string) (Archive, error) {
	c, err := s.begin()
	if err != nil {
		return Archive{}, err
	}
	return s.run(ctx, c, kind, by)
}

// begin claims the one backup slot.
func (s *Service) begin() (*domain.CommandState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.command != nil && !s.command.Finished() {
		return nil, ErrRunning
	}
	s.command = &domain.CommandState{ID: rand.Text()[:12], Name: "backup", State: domain.CommandRunning,
		Message: "Copying the database", StartedAt: s.o.Now().UTC()}
	return s.command, nil
}

// run writes the archive and reports the outcome on every channel: the
// command, the health entry, a history event and a log line.
func (s *Service) run(ctx context.Context, c *domain.CommandState, kind Kind, by string) (Archive, error) {
	s.publishCommand(by)
	start := s.o.Now()
	a, err := s.write(ctx, kind, by)
	took := s.o.Now().Sub(start)
	if err != nil {
		s.failed(kind, by, err)
		return a, err
	}
	s.completed(a, by, took)
	return a, nil
}

func (s *Service) write(ctx context.Context, kind Kind, by string) (Archive, error) {
	return s.writer(by).write(ctx, kind, by)
}

func (s *Service) writer(by string) writer {
	return writer{dir: s.o.DataDir, version: s.o.Version, now: s.o.Now, snapshot: s.o.Snapshot, free: s.o.FreeSpace, progress: s.progress(by)}
}

// progress reports a percentage below 100 at most every s.o.Every.
func (s *Service) progress(by string) func(pct int, msg string) {
	var last time.Time
	return func(pct int, msg string) {
		now := s.o.Now()
		if now.Sub(last) < s.o.Every {
			return
		}
		last = now
		s.mu.Lock()
		s.command.Progress, s.command.Message = min(pct, 99), msg
		s.mu.Unlock()
		s.publishCommand(by)
	}
}

func (s *Service) publishCommand(by string) {
	s.mu.Lock()
	c := *s.command
	s.mu.Unlock()
	s.publish(domain.EvCommandUpdated, by, c)
}

func (s *Service) finish(state domain.CommandStatus, msg string, result any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := s.o.Now().UTC()
	s.command.State, s.command.Message, s.command.FinishedAt, s.command.Result = state, msg, &at, result
	if state == domain.CommandCompleted {
		s.command.Progress = 100
	}
}

func (s *Service) completed(a Archive, by string, took time.Duration) {
	s.finish(domain.CommandCompleted, "", map[string]any{"file": a.Name, "sizeBytes": a.SizeBytes})
	s.publishCommand(by)
	s.o.Health.OK(ScheduleRef)
	s.o.Log.Info(logDone[by], "file", a.Name, "sizeBytes", a.SizeBytes, "duration", took.Round(time.Millisecond).String())
	s.publish(domain.EvBackupCompleted, by, domain.BackupEventData{File: a.Name, SizeBytes: a.SizeBytes, Kind: string(a.Kind),
		Reason: reasons[by], DurationMs: took.Milliseconds()})
}

func (s *Service) failed(kind Kind, by string, err error) {
	s.finish(domain.CommandFailed, err.Error(), nil)
	s.publishCommand(by)
	class := health.ClassPath
	if errors.Is(err, ErrInsufficientSpace) {
		class = health.ClassDiskFull
	}
	s.o.Health.Fail(ScheduleRef, class, "backup failed: "+err.Error())
	s.o.Log.Error("backup failed", "kind", kind, "err", err)
	s.publish(domain.EvBackupFailed, by, domain.BackupEventData{Kind: string(kind), Reason: reasons[by], Error: err.Error()})
}

// logDone is the log line of a finished backup, by who asked.
var logDone = map[string]string{BySchedule: "scheduled backup written", ByUser: "backup written", ByCLI: "backup written",
	ByRestore: "backup written"}

// reasons name why a backup ran in its events.
var reasons = map[string]string{BySchedule: "scheduled", ByUser: "manual", ByCLI: "cli", ByRestore: "before restore"}

// actors of events, by who asked.
var actors = map[string]string{BySchedule: "automation", ByUser: "user", ByCLI: "system", ByRestore: "system"}

func (s *Service) publish(t domain.EventType, by string, data any) {
	_, _ = s.o.Bus.Publish(domain.Event{Type: t, Actor: actors[by], Data: data}) // the bus logs its own failures
}

// Delete removes an archive by hand.
func (s *Service) Delete(name string) error {
	n, ok := Parse(name)
	if !ok {
		return ErrNotFound
	}
	if s.pendingArchive() == n.File {
		return ErrRestorePending
	}
	return s.remove(n, "deleted", ByUser)
}

func (s *Service) remove(n Name, reason, by string) error {
	path := filepath.Join(s.dir, n.File)
	st, err := os.Stat(path)
	if err != nil {
		return ErrNotFound
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	s.publish(domain.EvBackupRemoved, by, domain.BackupEventData{File: n.File, SizeBytes: st.Size(), Kind: string(n.Kind), Reason: reason})
	return nil
}

// Open opens an archive for download.
func (s *Service) Open(name string) (*os.File, Name, error) {
	n, ok := Parse(name)
	if !ok {
		return nil, n, ErrNotFound
	}
	f, err := os.Open(filepath.Join(s.dir, n.File))
	if err != nil {
		return nil, n, ErrNotFound
	}
	return f, n, nil
}

// ReadManifest reads only the manifest of an archive.
func ReadManifest(path string) (Manifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	return manifestOf(f)
}

func manifestOf(r io.Reader) (Manifest, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return Manifest{}, invalid("not a gzip file")
	}
	return readManifest(tar.NewReader(gz))
}
