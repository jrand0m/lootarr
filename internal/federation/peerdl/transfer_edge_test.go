// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/jrand0m/lootarr/internal/daywindow"
)

// memSource serves files from memory; body shapes what a range read returns.
type memSource struct {
	files    []testFile
	sizes    map[string]int64 // listed size when it differs from the data
	rangeErr error
	body     func(data []byte, off, n int64) io.Reader
	ranges   int
}

func (m *memSource) Manifest(context.Context) (Manifest, error) {
	man := Manifest{ETag: "e1"}
	for i, f := range m.files {
		size, ok := m.sizes[f.name]
		if !ok {
			size = int64(len(f.data))
		}
		man.Files = append(man.Files, ManifestFile{Index: i, Name: f.name, Size: size, SHA256: sum(f.data)})
	}
	return man, nil
}

func (m *memSource) Range(_ context.Context, f ManifestFile, _ string, off, n int64) (io.ReadCloser, error) {
	m.ranges++
	if m.rangeErr != nil {
		return nil, m.rangeErr
	}
	data := m.files[f.Index].data
	if m.body != nil {
		return io.NopCloser(m.body(data, off, n)), nil
	}
	return io.NopCloser(bytes.NewReader(data[off : off+n])), nil
}

func memRig(t *testing.T, src *memSource) *rig {
	t.Helper()
	r := newRig(t)
	r.tr.Source = src
	return r
}

// flakyStaging fails its operations as told.
type flakyStaging struct {
	Staging
	sizeFails    int // how many Size calls fail first
	appendFails  bool
	discardFails bool
}

var errDisk = errors.New("disk trouble")

func (s *flakyStaging) Size(name string) (int64, bool, error) {
	if s.sizeFails > 0 {
		s.sizeFails--
		return 0, false, errDisk
	}
	return s.Staging.Size(name)
}

func (s *flakyStaging) Append(name string) (io.WriteCloser, error) {
	if s.appendFails {
		return nil, errDisk
	}
	return s.Staging.Append(name)
}

func (s *flakyStaging) Discard(name string) error {
	if s.discardFails {
		return errDisk
	}
	return s.Staging.Discard(name)
}

func noProgressReported(t *testing.T, r *rig) {
	t.Helper()
	for _, s := range r.sink.got {
		if s.Done != 0 {
			t.Fatalf("nothing reached the disk, yet a report says %d bytes are done: %+v", s.Done, s)
		}
	}
}

func TestTransferRefusesANegativeFileSize(t *testing.T) {
	r := memRig(t, &memSource{files: []testFile{randomFile("a", 10, 1)}, sizes: map[string]int64{"a": -1}})
	f := failureOf(t, r.run())
	if !strings.Contains(f.Reason, "no size") {
		t.Fatalf("reason = %q", f.Reason)
	}
	if _, err := os.Stat(r.root); !os.IsNotExist(err) {
		t.Fatal("nothing may be staged for a manifest with a negative size")
	}
}

func TestTransferStopsWhenDroppingAGoneFileFails(t *testing.T) {
	r := newRig(t, randomFile("a", 20<<20, 1))
	r.peer.set(func(p *fakePeer) {
		p.swapAt, p.swap = 2, func(p *fakePeer) { p.files, p.etag = []testFile{randomFile("other", 10, 5)}, "e2" }
	})
	r.tr.Staging = &flakyStaging{Staging: r.stage, discardFails: true}
	if err := r.run(); !errors.Is(err, errDisk) {
		t.Fatalf("err = %v, want the discard failure", err)
	}
	if r.sink.last().State != StateStalled {
		t.Fatalf("status = %+v", r.sink.last())
	}
}

func TestTransferStallsWhenTheStagingSizeCannotBeRead(t *testing.T) {
	r := newRig(t, randomFile("a", 1000, 1))
	r.tr.Staging = &flakyStaging{Staging: r.stage, sizeFails: 1}
	if err := r.run(); !errors.Is(err, errDisk) {
		t.Fatalf("err = %v, want the staging failure", err)
	}
	if len(r.peer.rangeHeaders()) != 0 {
		t.Fatal("nothing may be fetched before the partial size is known")
	}
}

func TestTransferCommitsACompletePartialWithoutFetching(t *testing.T) {
	f := randomFile("a", 1000, 1)
	r := newRig(t, f)
	write(t, r.stage, "a", string(f.data))
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	sameBytes(t, r.content("a"), f.data)
	if got := r.peer.rangeHeaders(); len(got) != 0 {
		t.Fatalf("a complete partial needs no fetch, got %v", got)
	}
}

func TestTransferStallsWhenAnEmptyFileCannotBeCreated(t *testing.T) {
	r := memRig(t, &memSource{files: []testFile{randomFile("empty", 0, 1)}})
	r.tr.Staging = &flakyStaging{Staging: r.stage, appendFails: true}
	if err := r.run(); !errors.Is(err, errDisk) {
		t.Fatalf("err = %v, want the staging failure", err)
	}
}

func TestTransferReportsNoProgressWhenTheWindowWaitIsCancelled(t *testing.T) {
	r := newRig(t, randomFile("a", 1000, 1))
	r.tr.Window, _ = daywindow.Parse("22:00-06:00")
	ctx, cancel := context.WithCancel(context.Background())
	r.tr.Sink = sinkFunc(func(ctx context.Context, s Status) {
		r.sink.Report(ctx, s)
		if s.State == StateQueued {
			cancel()
		}
	})
	if err := r.tr.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	noProgressReported(t, r)
}

type sinkFunc func(ctx context.Context, s Status)

func (f sinkFunc) Report(ctx context.Context, s Status) { f(ctx, s) }

func TestTransferReportsNoProgressWhenARangeFails(t *testing.T) {
	r := memRig(t, &memSource{files: []testFile{randomFile("a", 1000, 1)}, rangeErr: io.ErrUnexpectedEOF})
	if err := r.run(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v", err)
	}
	if r.sink.last().State != StateStalled {
		t.Fatalf("status = %+v", r.sink.last())
	}
	noProgressReported(t, r)
}

func TestTransferReportsNoProgressWhenThePartialCannotBeOpened(t *testing.T) {
	r := memRig(t, &memSource{files: []testFile{randomFile("a", 1000, 1)}})
	r.tr.Staging = &flakyStaging{Staging: r.stage, appendFails: true}
	if err := r.run(); !errors.Is(err, errDisk) {
		t.Fatalf("err = %v", err)
	}
	noProgressReported(t, r)
}

func TestTransferTakesOnlyTheRangeFromABodyThatRunsOn(t *testing.T) {
	f := randomFile("a", 1000, 1)
	src := &memSource{files: []testFile{f}, body: func(data []byte, off, n int64) io.Reader {
		head := iotest.OneByteReader(bytes.NewReader(data[off : off+10])) // a slow start, byte by byte
		rest := bytes.NewReader(append(slices.Clone(data[off+10:off+n]), "trailing junk"...))
		return io.MultiReader(head, rest)
	}}
	r := memRig(t, src)
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	sameBytes(t, r.content("a"), f.data)
	if src.ranges != 1 {
		t.Fatalf("ranges = %d, want one", src.ranges)
	}
}

func TestTransferInsideTheWindowIsNeverQueued(t *testing.T) {
	r := newRig(t, randomFile("a", 1000, 1))
	r.tr.Window, _ = daywindow.Parse("11:00-13:00")
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	if got := r.sink.states(); len(got) != 2 || got[0] != StateDownloading || got[1] != StateCompleted {
		t.Fatalf("states = %v, want downloading then completed", got)
	}
	if r.clock.since(noon) != 0 {
		t.Fatal("an open window must not wait")
	}
}
