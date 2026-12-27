// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package filecheck

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/diskcall"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
)

// Job is the scheduled check; Interval its cadence.
const (
	Job      = "library.verify"
	Interval = time.Hour
)

// HealthType is the IntegrationHealth ref type of a root folder's library files.
const HealthType = "libraryFiles"

// ReasonMissing is the file.deleted reason of a file gone from disk.
const ReasonMissing = "missing"

// Ref is the health ref of the library files in the root folder at path.
func Ref(path string) domain.IntegrationRef {
	return domain.IntegrationRef{Type: HealthType, Key: domain.ObjectKey(path)}
}

// Why a root folder is not available.
var (
	ErrRootMissing = errors.New("the folder is missing")
	ErrRootNotDir  = errors.New("the path is not a directory")
	ErrRootEmpty   = errors.New("the folder is empty while library files are tracked in it; is it mounted?")
)

// ProbeRoot says whether a root folder may be trusted: nil when it exists,
// is a directory and lists at least one entry. Storage that does not answer
// in time may not be trusted.
func ProbeRoot(dir string) error {
	err, late := diskcall.Ask(context.Background(), diskcall.Shared, dir, func() error { return probeRoot(dir) })
	return errors.Join(late, err)
}

func probeRoot(dir string) error {
	fi, err := os.Stat(dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return ErrRootMissing
	case err != nil:
		return err
	case !fi.IsDir():
		return ErrRootNotDir
	}
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Readdirnames(1); err != nil {
		if errors.Is(err, io.EOF) {
			return ErrRootEmpty
		}
		return err
	}
	return nil
}

func statPath(path string) error {
	_, err := os.Stat(path)
	return err
}

// Library is the library-file persistence (store.Library).
type Library interface {
	Files(ctx context.Context) ([]domain.LibraryFile, error)
	Release(ctx context.Context, id int64, path string) ([]domain.ItemRef, bool, error)
}

// Publisher is the event bus.
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// Reporter records health (health.Registry).
type Reporter interface {
	Report(ref domain.IntegrationRef, o health.Observation) domain.IntegrationHealth
}

// Deps wires the checker.
type Deps struct {
	Roots  func() []string // configured root folders
	Files  Library
	Pub    Publisher
	Health Reporter
	// Active says whether files of a kind may change; nil = every kind.
	Active func(domain.MediaKind) bool
	// OnReleased runs once after a check that released files (the wanted
	// indexes are rebuilt from it); may be nil.
	OnReleased func(ctx context.Context) error
	// Storage holds a folder back while its storage is away; nil = always there.
	Storage domain.Storage
	Probe   func(root string) error // default ProbeRoot
	Stat    func(path string) error // default os.Stat
	Log     *slog.Logger
}

// Checker is the one writer that releases vanished library files.
type Checker struct {
	d  Deps
	mu sync.Mutex // one check at a time
}

// New returns a checker with defaults filled in.
func New(d Deps) *Checker {
	if d.Active == nil {
		d.Active = func(domain.MediaKind) bool { return true }
	}
	if d.OnReleased == nil {
		d.OnReleased = func(context.Context) error { return nil }
	}
	if d.Probe == nil {
		d.Probe = ProbeRoot
	}
	if d.Stat == nil {
		d.Stat = statPath
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Checker{d: d}
}

// Report is the result of a check: per root folder, and the files outside
// every root folder (not checked).
type Report struct {
	Roots   map[string]Count `json:"roots"`
	Outside int              `json:"outside"`
}

// Released is the number of records dropped.
func (r Report) Released() int {
	n := 0
	for _, c := range r.Roots {
		n += c.Released
	}
	return n
}

// Run checks every tracked file and reports each root folder's health (the job).
func (c *Checker) Run(ctx context.Context) error {
	rep, err := c.check(ctx, "")
	if err != nil {
		return err
	}
	for root, cnt := range rep.Roots {
		if !cnt.waits { // the storage tells the user itself
			c.d.Health.Report(Ref(root), Observe(cnt))
		}
	}
	return nil
}

// Folder checks the tracked files inside dir (one item on demand); health
// is left to the full check.
func (c *Checker) Folder(ctx context.Context, dir string) (Report, error) {
	if err := c.d.Storage.Check("", dir); err != nil {
		return Report{}, err // before the lock: a check may be stuck on that storage
	}
	return c.check(ctx, dir)
}

func (c *Checker) check(ctx context.Context, dir string) (Report, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	all, err := c.d.Files.Files(ctx)
	if err != nil {
		return Report{}, err
	}
	groups, outside := Group(c.d.Roots(), c.scope(all, dir))
	rep := Report{Roots: make(map[string]Count, len(groups)), Outside: outside}
	var errs []error
	for root, files := range groups {
		cnt, err := c.checkRoot(ctx, root, files)
		rep.Roots[root], errs = cnt, append(errs, err)
	}
	if rep.Released() > 0 {
		errs = append(errs, c.d.OnReleased(ctx))
	}
	c.d.Log.Info("library files checked", "released", rep.Released(), "outside", outside)
	return rep, errors.Join(errs...)
}

// scope keeps the files of active kinds inside dir ("" = everywhere).
func (c *Checker) scope(files []domain.LibraryFile, dir string) []domain.LibraryFile {
	var out []domain.LibraryFile
	for _, f := range files {
		if c.d.Active(f.Item.Kind) && (dir == "" || Under(dir, f.Path)) {
			out = append(out, f)
		}
	}
	return out
}

// checkRoot stats a root folder's files and releases the missing ones; the
// folder is probed before and again before anything is released.
func (c *Checker) checkRoot(ctx context.Context, root string, files []domain.LibraryFile) (Count, error) {
	cnt := Count{Tracked: len(files)}
	if len(files) == 0 || c.unavailable(root, &cnt) {
		return cnt, nil
	}
	missing := c.missing(files, &cnt)
	if len(missing) == 0 || c.unavailable(root, &cnt) {
		return cnt, nil
	}
	for _, f := range missing {
		ok, err := c.release(ctx, f)
		if err != nil {
			return cnt, err
		}
		if ok {
			cnt.Released++
		}
	}
	return cnt, nil
}

// missing stats every file and returns those the disk says do not exist;
// files it cannot stat count as not checked.
func (c *Checker) missing(files []domain.LibraryFile, cnt *Count) []domain.LibraryFile {
	var out []domain.LibraryFile
	for _, f := range files {
		switch Classify(c.d.Stat(f.Path)) {
		case Missing:
			out = append(out, f)
		case Unknown:
			cnt.Unchecked++
		}
	}
	cnt.Missing = len(out)
	return out
}

// unavailable probes the root; when it may not be trusted nothing in it is
// changed and every file counts as not checked.
func (c *Checker) unavailable(root string, cnt *Count) bool {
	err := c.d.Storage.Check("", root)
	cnt.waits = err != nil
	if err == nil {
		err = c.d.Probe(root)
	}
	if err == nil {
		return false
	}
	cnt.Unavailable, cnt.Missing, cnt.Unchecked = err.Error(), 0, cnt.Tracked
	c.d.Log.Warn("library files not checked: root folder unavailable", "root", root, "files", cnt.Tracked, "err", err)
	return true
}

// release drops a missing file's record after a last stat and publishes
// file.deleted for every item that lost it.
func (c *Checker) release(ctx context.Context, f domain.LibraryFile) (bool, error) {
	if Classify(c.d.Stat(f.Path)) != Missing {
		return false, nil
	}
	refs, ok, err := c.d.Files.Release(ctx, f.ID, f.Path)
	if err != nil || !ok {
		return false, err
	}
	if len(refs) == 0 {
		refs = []domain.ItemRef{f.Item}
	}
	items := make([]domain.EventItem, len(refs))
	for i, r := range refs {
		items[i] = domain.EventItem{Ref: r}
	}
	_, _ = c.d.Pub.Publish(domain.Event{Type: domain.EvFileDeleted, Actor: "system", Kind: f.Item.Kind, Items: items,
		Data: domain.FileEventData{Path: f.Path, Reason: ReasonMissing}})
	c.d.Log.Info("library file missing on disk; released", "path", f.Path, "items", len(refs))
	return true, nil
}
