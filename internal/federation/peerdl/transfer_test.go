// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/daywindow"
)

type recorder struct{ got []Status }

func (r *recorder) Report(_ context.Context, s Status) { r.got = append(r.got, s) }

func (r *recorder) last() Status { return r.got[len(r.got)-1] }

func (r *recorder) states() []State {
	var out []State
	for _, s := range r.got {
		if len(out) == 0 || out[len(out)-1] != s.State {
			out = append(out, s.State)
		}
	}
	return out
}

type rig struct {
	t     *testing.T
	peer  *fakePeer
	dir   string // parent of the staging folder
	root  string
	stage Staging
	sink  *recorder
	clock *fakeClock
	tr    Transfer
}

func newRig(t *testing.T, files ...testFile) *rig {
	t.Helper()
	r := &rig{t: t, peer: newPeer(t, files...), dir: t.TempDir(), sink: &recorder{}, clock: newClock(noon)}
	r.root = filepath.Join(r.dir, "stage")
	r.stage = NewDirStaging(r.root)
	r.tr = Transfer{Source: r.peer.source(), Staging: r.stage, Sink: r.sink, Clock: r.clock}
	return r
}

func (r *rig) run() error { return r.tr.Run(context.Background()) }

func (r *rig) content(name string) []byte {
	r.t.Helper()
	b, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(name)))
	if err != nil {
		r.t.Fatal(err)
	}
	return b
}

func (r *rig) onlyStageInParent() {
	r.t.Helper()
	entries, _ := os.ReadDir(r.dir)
	for _, e := range entries {
		if e.Name() != "stage" {
			r.t.Fatalf("something was written outside the staging folder: %s", e.Name())
		}
	}
}

func failureOf(t *testing.T, err error) *Failure {
	t.Helper()
	var f *Failure
	if !errors.As(err, &f) {
		t.Fatalf("want a Failure, got %v", err)
	}
	return f
}

func TestTransferFetchesEveryFileInRanges(t *testing.T) {
	files := []testFile{randomFile("CD1/01.flac", 20<<20, 1), randomFile("02.flac", 100, 2), randomFile("empty.txt", 0, 3)}
	r := newRig(t, files...)
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		sameBytes(t, r.content(f.name), f.data)
	}
	want := []string{"bytes=0-8388607", "bytes=8388608-16777215", "bytes=16777216-20971519", "bytes=0-99"}
	got := r.peer.rangeHeaders()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("ranges = %v, want %v", got, want)
	}
	last := r.sink.last()
	if last.State != StateCompleted || last.Done != int64(totalSize(files)) || last.Manifest.Size() != last.Done {
		t.Fatalf("last status = %+v", last)
	}
	r.onlyStageInParent()
}

func TestTransferReportsEachRange(t *testing.T) {
	r := newRig(t, randomFile("a", 20<<20, 1))
	_ = r.run()
	var done []int64
	for _, s := range r.sink.got {
		if s.State == StateDownloading {
			done = append(done, s.Done)
		}
	}
	if fmt.Sprint(done[len(done)-3:]) != fmt.Sprint([]int64{8 << 20, 16 << 20, 20 << 20}) {
		t.Fatalf("progress = %v", done)
	}
	if r.sink.states()[0] != StateDownloading {
		t.Fatalf("states = %v", r.sink.states())
	}
}

func TestTransferResumesFromThePartialSizeAfterACut(t *testing.T) {
	f := randomFile("a.flac", 20<<20, 1)
	r := newRig(t, f)
	r.peer.set(func(p *fakePeer) { p.cuts = []int{3 << 20} }) // the first range dies after 3 MiB
	err := r.run()
	if err == nil || errors.As(err, new(*Failure)) {
		t.Fatalf("a cut is not final: %v", err)
	}
	if r.sink.last().State != StateStalled || r.sink.last().Reason == "" {
		t.Fatalf("last status = %+v", r.sink.last())
	}
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	sameBytes(t, r.content("a.flac"), f.data)
	h := r.peer.rangeHeaders()
	if h[1] != fmt.Sprintf("bytes=%d-%d", 3<<20, 3<<20+8<<20-1) {
		t.Fatalf("the retry must continue at the partial size, got %v", h)
	}
	if got := r.peer.bytesServed(); got != int64(len(f.data)) {
		t.Fatalf("served %d bytes for %d: nothing may be sent twice", got, len(f.data))
	}
}

func TestTransferSkipsFilesAlreadyCommitted(t *testing.T) {
	a, b := randomFile("a", 1000, 1), randomFile("b", 1000, 2)
	r := newRig(t, a, b)
	r.peer.set(func(p *fakePeer) { p.cuts = []int{0, 0} })
	_ = r.run() // dies on the first range of a, nothing committed
	r.peer.set(func(p *fakePeer) { p.cuts = nil })
	_ = r.run()
	before := len(r.peer.rangeHeaders())
	if err := r.run(); err != nil { // everything is there: only verification
		t.Fatal(err)
	}
	if len(r.peer.rangeHeaders()) != before {
		t.Fatal("a finished transfer must not fetch again")
	}
	sameBytes(t, r.content("b"), b.data)
}

func TestTransferRetriesAChecksumMismatchThenSucceeds(t *testing.T) {
	f := randomFile("a", 1000, 1)
	r := newRig(t, f)
	r.peer.set(func(p *fakePeer) { p.corrupt = 2 })
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	sameBytes(t, r.content("a"), f.data)
	if got := r.peer.bytesServed(); got != 3000 {
		t.Fatalf("served %d, want three full deliveries", got)
	}
	attempts := 0
	for _, s := range r.sink.got {
		attempts = max(attempts, s.Attempts)
	}
	if attempts != 3 {
		t.Fatalf("attempts reported = %d, want 3", attempts)
	}
}

func TestTransferFailsAfterThreeChecksumMismatches(t *testing.T) {
	r := newRig(t, randomFile("a", 1000, 1), randomFile("b", 1000, 2))
	r.peer.set(func(p *fakePeer) { p.corrupt = 100 })
	f := failureOf(t, r.run())
	if !strings.Contains(f.Reason, "a") || !strings.Contains(f.Reason, "checksum") || !strings.Contains(f.Reason, "3") {
		t.Fatalf("reason = %q", f.Reason)
	}
	if got := r.peer.bytesServed(); got != 3000 {
		t.Fatalf("served %d, want exactly three tries", got)
	}
	if r.sink.last().State != StateFailed || r.sink.last().Reason != f.Reason {
		t.Fatalf("last status = %+v", r.sink.last())
	}
	if _, err := os.Stat(filepath.Join(r.root, "a.partial")); !os.IsNotExist(err) {
		t.Fatal("the bad file must be discarded")
	}
}

func TestTransferDiscardsAPartialLargerThanTheFile(t *testing.T) {
	f := randomFile("a", 1000, 1)
	r := newRig(t, f)
	write(t, r.stage, "a", strings.Repeat("x", 5000))
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	sameBytes(t, r.content("a"), f.data)
	if r.sink.last().Attempts != 1 {
		t.Fatal("an oversized partial is dropped up front, not by a failed verification")
	}
}

// shortDisk reports one byte less than what is on disk.
type shortDisk struct{ Staging }

func (s shortDisk) Size(name string) (int64, bool, error) {
	n, c, err := s.Staging.Size(name)
	return max(n-1, 0), c, err
}

func TestTransferChecksSizeBeforeTheChecksum(t *testing.T) {
	r := newRig(t, randomFile("a", 1000, 1))
	r.tr.Staging = shortDisk{r.stage}
	f := failureOf(t, r.run())
	if !strings.Contains(f.Reason, "size") {
		t.Fatalf("reason = %q", f.Reason)
	}
}

func TestTransferRereadsTheManifestWhenTheEtagChanges(t *testing.T) {
	upgraded := randomFile("a", 12<<20, 9)
	r := newRig(t, randomFile("a", 20<<20, 1))
	r.peer.set(func(p *fakePeer) {
		p.swapAt, p.swap = 2, func(p *fakePeer) { p.files, p.etag = []testFile{upgraded}, "e2" } // replaced after the first range
	})
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	sameBytes(t, r.content("a"), upgraded.data)
	if r.peer.manifest != 2 {
		t.Fatalf("manifests read = %d, want 2", r.peer.manifest)
	}
	if et := r.peer.etags; et[len(et)-1] != "e2" {
		t.Fatalf("etags used = %v", et)
	}
}

func TestTransferKeepsThePartialWhenOnlyTheEtagMoved(t *testing.T) {
	f := randomFile("a", 20<<20, 1)
	r := newRig(t, f)
	r.peer.set(func(p *fakePeer) { p.swapAt, p.swap = 2, func(p *fakePeer) { p.etag = "e2" } }) // another file changed
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	sameBytes(t, r.content("a"), f.data)
	if got := r.peer.bytesServed(); got != int64(len(f.data)) {
		t.Fatalf("served %d: the partial must survive an etag change of identical content", got)
	}
}

func TestTransferFollowsAManifestThatDroppedAFile(t *testing.T) {
	other := randomFile("other", 10, 5)
	r := newRig(t, randomFile("a", 20<<20, 1))
	r.peer.set(func(p *fakePeer) {
		p.swapAt, p.swap = 2, func(p *fakePeer) { p.files, p.etag = []testFile{other}, "e2" }
	})
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	sameBytes(t, r.content("other"), other.data)
	if _, err := os.Stat(filepath.Join(r.root, "a.partial")); !os.IsNotExist(err) {
		t.Fatal("what the peer no longer lists must not stay behind")
	}
}

func TestTransferGivesUpWhenThePeerKeepsChangingItsFiles(t *testing.T) {
	r := newRig(t, randomFile("a", 1000, 1))
	r.peer.set(func(p *fakePeer) { p.stale = true })
	f := failureOf(t, r.run())
	if !strings.Contains(f.Reason, "keep changing") || r.peer.manifest != 1+maxRereads {
		t.Fatalf("reason %q after %d manifests", f.Reason, r.peer.manifest)
	}
}

func TestTransferFailsWhenThePeerHasNothing(t *testing.T) {
	r := newRig(t, randomFile("a", 10, 1))
	r.peer.set(func(p *fakePeer) { p.status = 404 })
	f := failureOf(t, r.run())
	if r.sink.last().State != StateFailed || f.Reason == "" {
		t.Fatalf("status = %+v", r.sink.last())
	}
}

func TestTransferStallsWhenThePeerIsUnreachable(t *testing.T) {
	r := newRig(t, randomFile("a", 10, 1))
	r.peer.set(func(p *fakePeer) { p.status = 503 })
	err := r.run()
	if err == nil || errors.As(err, new(*Failure)) || r.sink.last().State != StateStalled {
		t.Fatalf("err %v, status %+v", err, r.sink.last())
	}
	r.peer.set(func(p *fakePeer) { p.status = 0 })
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
}

func TestTransferRefusesUnsafeManifests(t *testing.T) {
	cases := map[string][]testFile{
		"parent":    {randomFile("../escape", 10, 1)},
		"absolute":  {randomFile("/etc/x", 10, 1)},
		"duplicate": {randomFile("a", 10, 1), randomFile("a", 10, 2)},
		"unclean":   {randomFile("a/./b", 10, 1)},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, files...)
			failureOf(t, r.run())
			if len(r.peer.rangeHeaders()) != 0 {
				t.Fatal("nothing may be fetched for an unsafe manifest")
			}
			r.onlyStageInParent()
		})
	}
}

func TestTransferRefusesAManifestWithoutChecksums(t *testing.T) {
	r := newRig(t, randomFile("a", 10, 1))
	r.tr.Source = withoutChecksums{r.tr.Source}
	failureOf(t, r.run())
}

type withoutChecksums struct{ Source }

func (w withoutChecksums) Manifest(ctx context.Context) (Manifest, error) {
	m, err := w.Source.Manifest(ctx)
	for i := range m.Files {
		m.Files[i].SHA256 = ""
	}
	return m, err
}

// fullDisk accepts limit bytes and then reports no space left.
type fullDisk struct {
	Staging
	limit int64
}

func (f *fullDisk) Append(name string) (io.WriteCloser, error) {
	w, err := f.Staging.Append(name)
	return &fullWriter{WriteCloser: w, disk: f}, err
}

type fullWriter struct {
	io.WriteCloser
	disk *fullDisk
}

func (w *fullWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.disk.limit {
		return 0, &os.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}
	}
	w.disk.limit -= int64(len(p))
	return w.WriteCloser.Write(p)
}

func TestTransferFailsCleanlyWhenTheDiskIsFull(t *testing.T) {
	r := newRig(t, randomFile("a", 1<<20, 1), randomFile("b", 1<<20, 2))
	r.tr.Staging = &fullDisk{Staging: r.stage, limit: 1<<20 + 1000} // a fits, b does not
	f := failureOf(t, r.run())
	if !strings.Contains(f.Reason, "disk full") {
		t.Fatalf("reason = %q", f.Reason)
	}
	if r.sink.last().State != StateFailed {
		t.Fatalf("status = %+v", r.sink.last())
	}
	if _, err := os.Stat(r.root); !os.IsNotExist(err) {
		t.Fatal("the staging folder must be removed with every partial and finished file")
	}
}

func TestTransferStopsOnCancelWithoutReportingAFailure(t *testing.T) {
	r := newRig(t, randomFile("a", 1000, 1))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := r.tr.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	for _, s := range r.sink.got {
		if s.State == StateFailed || s.State == StateStalled {
			t.Fatalf("a stop is not a failure: %+v", s)
		}
	}
}

func TestTransferLimitsTheBandwidth(t *testing.T) {
	r := newRig(t, randomFile("a", 4<<20, 1))
	r.tr.Limit = NewBucket(1<<20, r.clock)
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	if got := r.clock.since(noon); got < 2900*time.Millisecond || got > 3200*time.Millisecond {
		t.Fatalf("4 MiB at 1 MiB/s took %v of fake time, want about 3s", got)
	}
}

func TestTransferWaitsForTheTimeWindow(t *testing.T) {
	f := randomFile("a", 1000, 1)
	r := newRig(t, f)
	r.tr.Window, _ = daywindow.Parse("22:00-06:00")
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	if got := r.clock.since(noon); got != 10*time.Hour {
		t.Fatalf("waited %v, want until 22:00", got)
	}
	if st := r.sink.states(); len(st) < 2 || st[1] != StateQueued {
		t.Fatalf("waiting for the window shows as queued, states = %v", st)
	}
	sameBytes(t, r.content("a"), f.data)
}

func TestTransferRechecksTheWindowBeforeEveryRange(t *testing.T) {
	r := newRig(t, randomFile("a", 20<<20, 1))
	r.tr.Window, _ = daywindow.Parse("11:00-12:01")
	r.tr.Limit = NewBucket(256<<10, r.clock) // the second range ends after 12:01
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	if r.clock.since(noon) < 22*time.Hour {
		t.Fatalf("a range that starts after the window closed must wait for tomorrow, waited %v", r.clock.since(noon))
	}
}

func TestTransferOf64MiBSurvivesThreeCutsResendingUnderOnePercent(t *testing.T) {
	files := []testFile{randomFile("CD1/01.flac", 40<<20, 1), randomFile("CD1/02.flac", 24<<20, 2)}
	r := newRig(t, files...)
	r.peer.set(func(p *fakePeer) { p.cuts = []int{5 << 20, 1 << 20, 7<<20 + 123} })
	runs := 0
	for err := error(io.ErrNoProgress); err != nil; runs++ {
		if runs > 6 {
			t.Fatal("never finished")
		}
		err = r.run()
	}
	if runs != 4 {
		t.Fatalf("runs = %d, want 3 interruptions and a finish", runs)
	}
	for _, f := range files {
		sameBytes(t, r.content(f.name), f.data)
	}
	total := int64(totalSize(files))
	if resent := r.peer.bytesServed() - total; resent*100 > total {
		t.Fatalf("re-sent %d of %d bytes", resent, total)
	}
}

func TestTransferReportsTheUnitSizeWhenDone(t *testing.T) {
	files := []testFile{randomFile("a", 1000, 1), randomFile("b", 300, 2)}
	r := newRig(t, files...)
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	if last := r.sink.last(); last.State != StateCompleted || last.Done != int64(totalSize(files)) {
		t.Fatalf("last status %+v, want done %d", last, totalSize(files))
	}
}
