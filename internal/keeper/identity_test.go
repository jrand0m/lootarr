// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/store"
)

// The comparison in these tests samples 4 blocks of 4 KiB.
const sampleBytes = 2 * 4 * (4 << 10)

// content is n bytes of a repeating pattern.
func content(n int) string {
	return strings.Repeat("0123456789abcdef", n/16+1)[:n]
}

// patch is s with b written at off.
func patch(s string, off int, b string) string {
	return s[:off] + b + s[off+len(b):]
}

// rec is a record of one torrent file in the env's save path.
func (e *env) files(files ...string) store.TorrentRecord {
	r := store.TorrentRecord{ID: 1, Client: "qb", SavePath: e.save}
	for _, f := range files {
		info, err := os.Stat(filepath.Join(e.save, f))
		size := int64(0)
		if err == nil {
			size = info.Size()
		}
		r.Files = append(r.Files, lifecycle.File{Path: f, Size: size})
	}
	return r
}

func (e *env) identify(r store.TorrentRecord, budget int64, downloads ...int64) []lifecycle.FileVerdict {
	return e.svc.identify(e.ctx, &pass{budget: budget}, r, downloads, checkFull)
}

func one(t *testing.T, vs []lifecycle.FileVerdict) lifecycle.FileVerdict {
	t.Helper()
	if len(vs) != 1 {
		t.Fatalf("verdicts: %+v", vs)
	}
	return vs[0]
}

func TestAHardlinkedImportIsShared(t *testing.T) {
	e := newEnv(t)
	e.write(filepath.Join(e.save, "M/m.mkv"), content(5000))
	lib := e.hardlink("M/m.mkv", 0, "M/m.mkv")
	v := one(t, e.identify(e.files("M/m.mkv"), 1<<30))
	if v.Class != lifecycle.ClassShared || v.LibraryFile != lib.ID || !v.Importable || v.Size != 5000 {
		t.Fatalf("verdict: %+v", v)
	}
	if e.lim.n != 0 {
		t.Fatalf("a hardlink is found without reading: %d bytes", e.lim.n)
	}
}

func TestTheSamePathIsShared(t *testing.T) {
	e := newEnv(t)
	e.save = e.library // the client saves into the library
	lib := e.libraryFile("M/m.mkv", content(100), 0, "")
	v := one(t, e.identify(e.files("M/m.mkv"), 1<<30))
	if v.Class != lifecycle.ClassShared || v.LibraryFile != lib.ID {
		t.Fatalf("verdict: %+v", v)
	}
}

func TestASymlinkIsShared(t *testing.T) {
	e := newEnv(t)
	target := filepath.Join(e.dir, "elsewhere.mkv")
	e.write(target, "x")
	must(t, os.MkdirAll(filepath.Join(e.save, "M"), 0o755))
	if err := os.Symlink(target, filepath.Join(e.save, "M/m.mkv")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if v := one(t, e.identify(e.files("M/m.mkv"), 1<<30)); v.Class != lifecycle.ClassShared || v.LibraryFile != 0 {
		t.Fatalf("verdict: %+v", v)
	}
}

func TestAnEqualCopyIsACopy(t *testing.T) {
	e := newEnv(t)
	data := content(64 << 10)
	e.write(filepath.Join(e.save, "M/m.mkv"), data)
	lib := e.libraryFile("M/m.mkv", data, 0, "")
	v := one(t, e.identify(e.files("M/m.mkv"), 1<<30))
	if v.Class != lifecycle.ClassCopy || v.LibraryFile != lib.ID || v.LibModTime.IsZero() || v.ModTime.IsZero() {
		t.Fatalf("verdict: %+v", v)
	}
	if e.lim.n < sampleBytes+2*int64(len(data)) {
		t.Fatalf("a copy is confirmed by the samples and the whole file: %d bytes", e.lim.n)
	}
}

func TestACopyDifferingInItsLastBlockFailsTheSamples(t *testing.T) {
	e := newEnv(t)
	data := content(64 << 10)
	e.write(filepath.Join(e.save, "M/m.mkv"), data)
	e.libraryFile("M/m.mkv", patch(data, len(data)-1, "!"), 0, "")
	if v := one(t, e.identify(e.files("M/m.mkv"), 1<<30)); v.Class != lifecycle.ClassNone || v.LibraryFile != 0 {
		t.Fatalf("verdict: %+v", v)
	}
	if e.lim.n != sampleBytes {
		t.Fatalf("only the samples are read: %d bytes, want %d", e.lim.n, sampleBytes)
	}
}

func TestACopyDifferingBetweenTheSamplesFailsTheFullPass(t *testing.T) {
	e := newEnv(t)
	data := content(64 << 10)
	e.write(filepath.Join(e.save, "M/m.mkv"), data)
	e.libraryFile("M/m.mkv", patch(data, 10_000, "!"), 0, "") // samples at 0, ~20 KiB, ~40 KiB, the end
	if v := one(t, e.identify(e.files("M/m.mkv"), 1<<30)); v.Class != lifecycle.ClassNone {
		t.Fatalf("verdict: %+v", v)
	}
	if e.lim.n <= sampleBytes {
		t.Fatalf("the full pass runs: %d bytes", e.lim.n)
	}
}

func TestASmallFileSkipsTheSamples(t *testing.T) {
	e := newEnv(t)
	data := content(16 << 10) // exactly the sampled bytes of one side
	e.write(filepath.Join(e.save, "M/m.mkv"), data)
	e.libraryFile("M/m.mkv", data, 0, "")
	if v := one(t, e.identify(e.files("M/m.mkv"), 2*int64(len(data)))); v.Class != lifecycle.ClassCopy {
		t.Fatalf("verdict: %+v", v)
	}
	if e.lim.n != 2*chunk {
		t.Fatalf("one streamed chunk: %d bytes", e.lim.n)
	}
}

func TestASizeMismatchIsNotACopy(t *testing.T) {
	e := newEnv(t)
	e.write(filepath.Join(e.save, "M/m.mkv"), content(100))
	lib := e.libraryFile("M/m.mkv", content(101), 7, "M/m.mkv")
	v := one(t, e.identify(e.files("M/m.mkv"), 1<<30, 7))
	if v.Class != lifecycle.ClassNone || e.lim.n != 0 || lib.ID == 0 {
		t.Fatalf("verdict %+v after %d bytes", v, e.lim.n)
	}
}

func TestAMissingFileAndAnInvisibleSavePath(t *testing.T) {
	e := newEnv(t)
	r := e.files("M/gone.mkv")
	if v := one(t, e.identify(r, 1<<30)); v.Class != lifecycle.ClassMissing {
		t.Fatalf("missing: %+v", v)
	}
	r.SavePath = "downloads" // a client path lootarr cannot see
	e.write(filepath.Join(e.save, "M/m.mkv"), "x")
	r.Files = []lifecycle.File{{Path: "M/m.mkv", Size: 1}}
	vs := e.identify(r, 1<<30)
	if one(t, vs).Class != lifecycle.ClassMissing || lifecycle.Judge(vs) != lifecycle.VerdictUnknown {
		t.Fatalf("not visible: %+v", vs)
	}
}

func TestTheImportRecordIsTriedFirst(t *testing.T) {
	e := newEnv(t)
	data := content(100)
	e.write(filepath.Join(e.save, "M/m.mkv"), data)
	sizeTwin := e.libraryFile("Other/twin.mkv", data, 0, "") // same size and content, found by size
	imported := e.libraryFile("M/m.mkv", data, 9, "M/m.mkv")
	if v := one(t, e.identify(e.files("M/m.mkv"), 1<<30, 9)); v.LibraryFile != imported.ID {
		t.Fatalf("verdict %+v, imported %d, twin %d", v, imported.ID, sizeTwin.ID)
	}
	if v := one(t, e.identify(e.files("M/m.mkv"), 1<<30)); v.LibraryFile != sizeTwin.ID {
		t.Fatalf("without the import, by size: %+v", v)
	}
}

func TestAnImportWithoutALibraryFileIsIgnored(t *testing.T) {
	e := newEnv(t)
	e.write(filepath.Join(e.save, "M/m.nfo"), "info")
	e.write(filepath.Join(e.library, "M/m.nfo"), "info")
	must(t, e.st.Library().RecordImport(e.ctx, 9, filepath.Join(e.save, "M/m.nfo"), filepath.Join(e.library, "M/m.nfo"), 0))
	v := one(t, e.identify(e.files("M/m.nfo"), 1<<30, 9))
	if v.Class != lifecycle.ClassNone || v.Importable {
		t.Fatalf("verdict: %+v", v)
	}
}

func TestTheBudgetLeavesFilesCheckingForTheNextRun(t *testing.T) {
	e := newEnv(t)
	a, b := content(20<<10), content(24<<10) // sizes differ: each has one candidate
	e.write(filepath.Join(e.save, "M/a.mkv"), a)
	e.write(filepath.Join(e.save, "M/b.mkv"), b)
	e.libraryFile("M/a.mkv", a, 0, "")
	e.libraryFile("M/b.mkv", b, 0, "")
	r := e.files("M/a.mkv", "M/b.mkv")
	budget := int64(sampleBytes + 2*len(b)) // room for one comparison
	vs := e.identify(r, budget)
	if vs[0].Class != lifecycle.ClassCopy || vs[1].Class != lifecycle.ClassChecking || lifecycle.Judge(vs) != lifecycle.VerdictChecking {
		t.Fatalf("first run: %+v", vs)
	}
	r.VerdictFiles = vs
	e.lim.n = 0
	vs = e.identify(r, budget)
	if vs[0].Class != lifecycle.ClassCopy || vs[1].Class != lifecycle.ClassCopy || e.lim.n != sampleBytes+2*chunk {
		t.Fatalf("next run (%d bytes): %+v", e.lim.n, vs)
	}
	if vs := e.identify(e.files("M/b.mkv"), sampleBytes+2*int64(len(b))-1); vs[0].Class != lifecycle.ClassChecking {
		t.Fatalf("a byte short of the whole file: %+v", vs)
	}
	if vs := e.identify(e.files("M/b.mkv"), 0); vs[0].Class != lifecycle.ClassChecking {
		t.Fatalf("no budget, no comparison: %+v", vs)
	}
}

func TestACachedVerdictIsReusedWhileBothFilesStayTheSame(t *testing.T) {
	e := newEnv(t)
	data := content(64 << 10)
	torrentPath := filepath.Join(e.save, "M/m.mkv")
	e.write(torrentPath, data)
	lib := e.libraryFile("M/m.mkv", data, 0, "")
	r := e.files("M/m.mkv")
	r.VerdictFiles = e.identify(r, 1<<30)
	e.lim.n = 0
	if v := one(t, e.identify(r, 1<<30)); v.Class != lifecycle.ClassCopy || e.lim.n != 0 {
		t.Fatalf("reused: %+v after %d bytes", v, e.lim.n)
	}
	later := time.Now().Add(time.Hour)
	must(t, os.Chtimes(lib.Path, later, later)) // the library side changed
	if one(t, e.identify(r, 1<<30)); e.lim.n == 0 {
		t.Fatal("a changed library file is compared again")
	}
	r.VerdictFiles = e.identify(r, 1<<30)
	e.lim.n = 0
	must(t, os.Chtimes(torrentPath, later.Add(time.Hour), later.Add(time.Hour))) // the torrent side changed
	if one(t, e.identify(r, 1<<30)); e.lim.n == 0 {
		t.Fatal("a changed torrent file is compared again")
	}
	r.VerdictFiles = e.identify(r, 1<<30)
	must(t, os.Remove(lib.Path))
	if v := one(t, e.identify(r, 1<<30)); v.Class != lifecycle.ClassNone {
		t.Fatalf("a library file gone: %+v", v)
	}
}

func TestTheStatOnlyCheckReadsNothing(t *testing.T) {
	e := newEnv(t)
	data := content(64 << 10)
	e.write(filepath.Join(e.save, "M/copy.mkv"), data)
	e.write(filepath.Join(e.save, "M/link.mkv"), content(70<<10))
	e.libraryFile("M/copy.mkv", data, 0, "")
	e.hardlink("M/link.mkv", 0, "M/link.mkv")
	vs := e.svc.identify(e.ctx, &pass{budget: 1 << 30}, e.files("M/copy.mkv", "M/link.mkv"), nil, checkStat)
	if vs[0].Class != lifecycle.ClassNone || vs[1].Class != lifecycle.ClassShared || e.lim.n != 0 {
		t.Fatalf("verdicts %+v after %d bytes", vs, e.lim.n)
	}
}
