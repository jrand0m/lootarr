// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"syscall"

	"github.com/jrand0m/lootarr/internal/daywindow"
)

// Transfer limits.
const (
	// RangeSize is the size of one range request; a cut loses at most the
	// unwritten rest of one.
	RangeSize = 8 << 20
	// MaxAttempts is how often a file is fetched before a checksum or size
	// mismatch fails the transfer.
	MaxAttempts = 3

	maxRereads = 3
	copyChunk  = 64 << 10
)

// State is where a transfer stands.
type State string

// Transfer states.
const (
	StateQueued      State = "queued" // waiting for the time window
	StateDownloading State = "downloading"
	StateStalled     State = "stalled" // peer unreachable; a later run resumes
	StateCompleted   State = "completed"
	StateFailed      State = "failed"
)

// Status is one progress report.
type Status struct {
	State    State
	Manifest Manifest
	Done     int64 // bytes of the unit on disk
	Attempts int   // tries of the current file (1 = first)
	Reason   string
}

// Sink receives the progress; it is the only place transfer progress goes.
type Sink interface {
	Report(ctx context.Context, s Status)
}

// Failure is a final result: running again would end the same way.
type Failure struct{ Reason string }

func (f *Failure) Error() string { return f.Reason }

// Transfer moves one unit from a peer into a staging folder. Run it again
// after any other error: it resumes from what is on disk.
type Transfer struct {
	Source  Source
	Staging Staging
	Sink    Sink
	Clock   Clock
	Limit   *Bucket          // nil = unlimited
	Window  daywindow.Window // zero = always
	// Free reports the bytes free in the staging folder's file system; nil
	// (or an error) skips the room check.
	Free func() (int64, error)
}

// ErrNoRoom ends a run that waits for free space; the partial files stay.
var ErrNoRoom = errors.New("not enough free space in the staging folder")

// roomMargin is the least free space kept beyond a unit's bytes.
const roomMargin = 1 << 30

// roomNeeded is the free space a unit needs: what is still to fetch plus a
// tenth of the unit, at least 1 GiB.
func roomNeeded(m Manifest, onDisk int64) int64 {
	return m.Size() - onDisk + max(m.Size()/10, roomMargin)
}

// Run fetches and verifies every file of the peer's manifest. It returns nil
// when all files are committed in the staging folder, a *Failure when the
// transfer cannot succeed (the staging folder is also cleared when the disk
// is full), and another error when it was interrupted.
func (t Transfer) Run(ctx context.Context) error {
	j := &job{Transfer: t}
	return j.finish(ctx, j.run(ctx))
}

type job struct {
	Transfer
	man      Manifest
	finished int64 // bytes of the files already committed
	n        int64 // bytes of the current file on disk
	try      int
	rereads  int
}

type mismatch struct{ what string }

func (m *mismatch) Error() string { return m.what + " mismatch" }

func (j *job) run(ctx context.Context) error {
	if err := j.readManifest(ctx); err != nil {
		return err
	}
	if err := j.room(); err != nil {
		return err
	}
	for {
		err := j.runFiles(ctx)
		if !errors.Is(err, ErrETagChanged) {
			return err
		}
		if err := j.reread(ctx); err != nil {
			return err
		}
	}
}

func (j *job) runFiles(ctx context.Context) error {
	j.finished = 0
	for _, f := range j.man.Files {
		if err := j.file(ctx, f); err != nil {
			return err
		}
		j.finished, j.n = j.finished+f.Size, 0
	}
	return nil
}

func (j *job) readManifest(ctx context.Context) error {
	m, err := j.Source.Manifest(ctx)
	if err != nil {
		return err
	}
	if err := validate(m); err != nil {
		return err
	}
	j.man = m
	j.report(ctx, StateDownloading, "")
	return nil
}

// room refuses to start while the staging disk lacks room for the unit.
func (j *job) room() error {
	if j.Free == nil {
		return nil
	}
	free, err := j.Free()
	if err != nil {
		return nil
	}
	if need := roomNeeded(j.man, j.onDisk()); free < need {
		return fmt.Errorf("%w: %d bytes free, %d needed", ErrNoRoom, free, need)
	}
	return nil
}

// onDisk is how many bytes of the unit the staging folder holds already.
func (j *job) onDisk() int64 {
	var n int64
	for _, f := range j.man.Files {
		size, _, _ := j.Staging.Size(f.Name)
		n += min(size, f.Size)
	}
	return n
}

// reread takes the peer's new manifest after its files changed and drops
// what no longer matches it.
func (j *job) reread(ctx context.Context) error {
	if j.rereads++; j.rereads > maxRereads {
		return &Failure{Reason: "the peer's files keep changing"}
	}
	old := j.man
	if err := j.readManifest(ctx); err != nil {
		return err
	}
	for _, f := range old.Files {
		if !slices.Contains(j.man.Files, f) { // names are unique: f is gone or changed
			if err := j.Staging.Discard(f.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

func validate(m Manifest) error {
	if len(m.Files) == 0 {
		return &Failure{Reason: "the peer's manifest lists no files"}
	}
	seen := map[string]bool{}
	for _, f := range m.Files {
		switch {
		case !validName(f.Name) || seen[f.Name]:
			return &Failure{Reason: fmt.Sprintf("the peer's manifest has an unusable file name %q", f.Name)}
		case f.Size < 0 || len(f.SHA256) != sha256.Size*2:
			return &Failure{Reason: fmt.Sprintf("the peer's manifest has no size or checksum for %q", f.Name)}
		}
		seen[f.Name] = true
	}
	return nil
}

// file fetches one file until it verifies, at most MaxAttempts times.
func (j *job) file(ctx context.Context, f ManifestFile) error {
	for j.try = 1; ; j.try++ {
		err := j.fetch(ctx, f)
		if err == nil {
			err = j.verify(f)
		}
		var m *mismatch
		if !errors.As(err, &m) {
			return err
		}
		if err := j.Staging.Discard(f.Name); err != nil {
			return err
		}
		if j.try == MaxAttempts {
			return &Failure{Reason: fmt.Sprintf("%s: %s after %d attempts", f.Name, m, MaxAttempts)}
		}
	}
}

// fetch brings the file's partial copy to its full size, continuing where the
// partial file ends.
func (j *job) fetch(ctx context.Context, f ManifestFile) error {
	n, committed, err := j.Staging.Size(f.Name)
	if err != nil || committed {
		return err
	}
	if n > f.Size {
		n = 0
		if err := j.Staging.Discard(f.Name); err != nil {
			return err
		}
	}
	for j.n = n; j.n < f.Size; {
		got, err := j.fetchRange(ctx, f, j.n)
		j.n += got
		j.report(ctx, StateDownloading, "")
		if err != nil {
			return err
		}
	}
	return j.touch(f)
}

// touch makes sure the partial file exists to be committed, also when the
// file is empty and nothing was fetched.
func (j *job) touch(f ManifestFile) error {
	w, err := j.Staging.Append(f.Name)
	if err != nil {
		return err
	}
	return w.Close()
}

func (j *job) fetchRange(ctx context.Context, f ManifestFile, off int64) (int64, error) {
	if err := j.awaitWindow(ctx); err != nil {
		return 0, err
	}
	n := min(RangeSize, f.Size-off)
	rc, err := j.Source.Range(ctx, f, j.man.ETag, off, n)
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	w, err := j.Staging.Append(f.Name)
	if err != nil {
		return 0, err
	}
	got, err := j.copy(ctx, w, rc, n)
	return got, errors.Join(err, w.Close())
}

// copy moves exactly n bytes through the bandwidth bucket; a body that ends
// early is an interruption.
func (j *job) copy(ctx context.Context, w io.Writer, r io.Reader, n int64) (int64, error) {
	buf := make([]byte, copyChunk)
	var got int64
	for got < n {
		k, err := r.Read(buf[:min(int64(len(buf)), n-got)])
		if werr := j.write(ctx, w, buf[:k]); werr != nil {
			return got, werr
		}
		got += int64(k)
		if err == io.EOF && got < n {
			err = io.ErrUnexpectedEOF
		}
		if err != nil && err != io.EOF {
			return got, err
		}
	}
	return got, nil
}

func (j *job) write(ctx context.Context, w io.Writer, p []byte) error {
	if len(p) == 0 {
		return nil
	}
	if err := j.Limit.Wait(ctx, len(p)); err != nil {
		return err
	}
	_, err := w.Write(p)
	return err
}

func (j *job) awaitWindow(ctx context.Context) error {
	d := j.Window.Wait(j.Clock.Now())
	if d == 0 {
		return nil
	}
	j.report(ctx, StateQueued, "waiting for the transfer window")
	return j.Clock.Sleep(ctx, d)
}

// verify checks size, then SHA-256, and gives the file its final name.
func (j *job) verify(f ManifestFile) error {
	n, committed, err := j.Staging.Size(f.Name)
	if err != nil {
		return err
	}
	if n != f.Size {
		return &mismatch{what: "size"}
	}
	if err := j.checksum(f); err != nil || committed {
		return err
	}
	return j.Staging.Commit(f.Name)
}

func (j *job) checksum(f ManifestFile) error {
	r, err := j.Staging.Read(f.Name)
	if err != nil {
		return err
	}
	defer r.Close()
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), f.SHA256) {
		return &mismatch{what: "checksum"}
	}
	return nil
}

func (j *job) report(ctx context.Context, s State, reason string) {
	j.Sink.Report(ctx, Status{State: s, Manifest: j.man, Done: j.finished + j.n, Attempts: j.try, Reason: reason})
}

// finish reports how the run ended. A stop on cancel is not reported.
func (j *job) finish(ctx context.Context, err error) error {
	if err == nil {
		j.report(ctx, StateCompleted, "")
		return nil
	}
	if ctx.Err() != nil {
		return err
	}
	if errors.Is(err, ErrNoRoom) {
		j.report(ctx, StateQueued, "waiting for free space: "+err.Error())
		return err
	}
	f := j.failure(err)
	if f == nil {
		j.report(ctx, StateStalled, err.Error())
		return err
	}
	j.report(ctx, StateFailed, f.Reason)
	return f
}

// failure is the final failure an error stands for, nil for an interruption
// that a later run may get past.
func (j *job) failure(err error) *Failure {
	var f *Failure
	switch {
	case errors.As(err, &f):
		return f
	case errors.Is(err, ErrNotFound):
		return &Failure{Reason: "the peer no longer has the files"}
	case errors.Is(err, syscall.ENOSPC):
		_ = j.Staging.Clear()
		return &Failure{Reason: "disk full: " + err.Error()}
	}
	return nil
}
