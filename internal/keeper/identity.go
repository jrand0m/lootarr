// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"

	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/store"
)

// The identity check: is a torrent's file the library's own file on disk
// (shared), a separate file with the same content (copy), or not in the
// library at all? Library candidates are the files an import brought from
// the torrent's downloads, then every library file of the same size. A
// candidate at the same path or on the same inode is shared; one of equal
// size is compared: sampled blocks first, then the whole file. Reads are
// paced and bounded per run; a file whose comparison did not fit is
// checking and waits for the next run. Verdicts are cached on the record
// and reused while both files keep their size and modification time.

// chunk is the buffer of the streaming comparison.
const chunk = 64 << 10

// errBudget stops a comparison the run has no bytes left for.
var errBudget = errors.New("comparison budget spent")

// checkMode says how far the identity check goes.
type checkMode int

const (
	checkFull checkMode = iota // compare contents of equal-size candidates
	checkStat                  // only find shared files: no content is read
)

// candidate is a library file a torrent file may match.
type candidate struct {
	id   int64
	path string
}

// pass is one run's comparison allowance.
type pass struct{ budget int64 }

// spend takes n bytes from the allowance, or fails when it has fewer.
func (p *pass) spend(n int64) error {
	if n > p.budget {
		return errBudget
	}
	p.budget -= n
	return nil
}

// identify checks every file of a torrent against the library; downloads
// are lootarr's downloads of it, whose imports are tried first.
func (s *Service) identify(ctx context.Context, p *pass, rec store.TorrentRecord, downloads []int64, mode checkMode) []lifecycle.FileVerdict {
	imports := s.importCandidates(ctx, downloads)
	cached := map[string]lifecycle.FileVerdict{}
	for _, v := range rec.VerdictFiles {
		cached[v.Path] = v
	}
	largest := largestOf(rec.Files)
	out := make([]lifecycle.FileVerdict, len(rec.Files))
	for i, f := range rec.Files {
		local := filepath.Join(rec.SavePath, f.Path)
		out[i] = s.identifyFile(ctx, p, local, f.Path, imports[local], cached[f.Path], mode)
		out[i].Importable = s.d.Importable(f.Path, f.Size, largest)
	}
	return out
}

// largestOf is the size of a torrent's biggest file.
func largestOf(files []lifecycle.File) int64 {
	var n int64
	for _, f := range files {
		n = max(n, f.Size)
	}
	return n
}

// importCandidates maps each source file the downloads' imports took to its
// library files.
func (s *Service) importCandidates(ctx context.Context, downloads []int64) map[string][]candidate {
	out := map[string][]candidate{}
	for _, id := range downloads {
		recs, err := s.d.Library.ImportsOfDownload(ctx, id)
		s.warn("read the imports of a download", err, "download", id)
		for _, r := range recs {
			if r.FileID != 0 {
				src := filepath.Clean(r.Source)
				out[src] = append(out[src], candidate{id: r.FileID, path: r.Dest})
			}
		}
	}
	return out
}

// identifyFile checks one torrent file.
func (s *Service) identifyFile(ctx context.Context, p *pass, local, rel string, imports []candidate,
	cached lifecycle.FileVerdict, mode checkMode) lifecycle.FileVerdict {
	v := lifecycle.FileVerdict{Path: rel, Class: lifecycle.ClassMissing}
	info, err := s.d.FS.Lstat(local)
	if err != nil || !filepath.IsAbs(local) {
		return v // not on disk, or the save path is not visible here
	}
	v.Size, v.ModTime, v.Class = info.Size(), info.ModTime(), lifecycle.ClassShared
	if !info.Mode().IsRegular() {
		return v // a link or a special file is never deleted
	}
	if s.reusable(ctx, cached, info) {
		return cached
	}
	return s.match(ctx, p, local, info, v, s.candidates(ctx, imports, info.Size()), mode)
}

// reusable reports a cached match whose two files kept their size and
// modification time.
func (s *Service) reusable(ctx context.Context, c lifecycle.FileVerdict, info fs.FileInfo) bool {
	if c.LibraryFile == 0 || c.Size != info.Size() || !c.ModTime.Equal(info.ModTime()) {
		return false
	}
	lib, ok := s.libraryInfo(ctx, c.LibraryFile)
	return ok && lib.Size() == c.Size && lib.ModTime().Equal(c.LibModTime)
}

// libraryInfo stats a library file by id.
func (s *Service) libraryInfo(ctx context.Context, id int64) (fs.FileInfo, bool) {
	f, ok, err := s.d.Library.File(ctx, id)
	if err != nil || !ok {
		return nil, false
	}
	info, err := s.d.FS.Lstat(f.Path)
	return info, err == nil
}

// candidates are the import's library files, then every library file of
// the size, each once.
func (s *Service) candidates(ctx context.Context, imports []candidate, size int64) []candidate {
	files, err := s.d.Library.FilesBySize(ctx, size)
	s.warn("read library files by size", err, "size", size)
	out := append([]candidate(nil), imports...)
	for _, f := range files {
		out = append(out, candidate{id: f.ID, path: f.Path})
	}
	seen := map[int64]bool{}
	uniq := out[:0]
	for _, c := range out {
		if !seen[c.id] {
			seen[c.id] = true
			uniq = append(uniq, c)
		}
	}
	return uniq
}

// sized is a candidate of the torrent file's size, with its stat.
type sized struct {
	candidate
	info fs.FileInfo
}

// match classifies a regular torrent file against its candidates: shared
// first (same path or inode), then copy by content.
func (s *Service) match(ctx context.Context, p *pass, local string, info fs.FileInfo, v lifecycle.FileVerdict,
	cands []candidate, mode checkMode) lifecycle.FileVerdict {
	var equalSize []sized
	for _, c := range cands {
		ci, err := s.d.FS.Lstat(c.path)
		if err != nil {
			continue
		}
		if filepath.Clean(c.path) == local || s.d.FS.SameFile(info, ci) {
			return found(v, lifecycle.ClassShared, c.id, ci)
		}
		if ci.Mode().IsRegular() && ci.Size() == info.Size() {
			equalSize = append(equalSize, sized{c, ci})
		}
	}
	v.Class = lifecycle.ClassNone
	if mode == checkStat {
		return v
	}
	return s.compareAll(ctx, p, local, v, equalSize)
}

// compareAll compares the torrent file with each equal-size candidate until
// one holds the same content.
func (s *Service) compareAll(ctx context.Context, p *pass, local string, v lifecycle.FileVerdict, cands []sized) lifecycle.FileVerdict {
	for _, c := range cands {
		same, err := s.sameContent(ctx, p, local, c.path, v.Size)
		switch {
		case errors.Is(err, errBudget):
			v.Class = lifecycle.ClassChecking
			return v
		case err != nil:
			s.warn("compare a torrent file with the library", err, "file", local)
		case same:
			return found(v, lifecycle.ClassCopy, c.id, c.info)
		}
	}
	return v
}

// found is v matched to a library file.
func found(v lifecycle.FileVerdict, class lifecycle.FileClass, id int64, lib fs.FileInfo) lifecycle.FileVerdict {
	v.Class, v.LibraryFile, v.LibModTime = class, id, lib.ModTime()
	return v
}

// sameContent compares two files of the same size: sampled blocks first
// when the file is larger than the samples, then the whole file.
func (s *Service) sameContent(ctx context.Context, p *pass, a, b string, size int64) (bool, error) {
	fa, err := s.d.FS.Open(a)
	if err != nil {
		return false, err
	}
	defer fa.Close()
	fb, err := s.d.FS.Open(b)
	if err != nil {
		return false, err
	}
	defer fb.Close()
	if size > int64(s.d.Blocks)*s.d.BlockSize {
		if same, err := s.sampled(ctx, p, fa, fb, size); err != nil || !same {
			return false, err
		}
	}
	return s.streamed(ctx, p, fa, fb, size)
}

// sampled compares Blocks blocks spread from the start to the end.
func (s *Service) sampled(ctx context.Context, p *pass, fa, fb File, size int64) (bool, error) {
	bs, n := s.d.BlockSize, int64(s.d.Blocks)
	if err := p.spend(2 * bs * n); err != nil {
		return false, err
	}
	ba, bb := make([]byte, bs), make([]byte, bs)
	for i := range n {
		off := i * (size - bs) / (n - 1)
		if err := s.d.Limiter.Wait(ctx, 2*bs); err != nil {
			return false, err
		}
		if same, err := sameAt(fa, fb, ba, bb, off); err != nil || !same {
			return false, err
		}
	}
	return true, nil
}

// sameAt compares one block of two files.
func sameAt(fa, fb File, ba, bb []byte, off int64) (bool, error) {
	if _, err := fa.ReadAt(ba, off); err != nil {
		return false, err
	}
	if _, err := fb.ReadAt(bb, off); err != nil {
		return false, err
	}
	return bytes.Equal(ba, bb), nil
}

// streamed compares two files from the start to the first difference.
func (s *Service) streamed(ctx context.Context, p *pass, fa, fb File, size int64) (bool, error) {
	if err := p.spend(2 * size); err != nil {
		return false, err
	}
	ba, bb := make([]byte, chunk), make([]byte, chunk)
	for {
		if err := s.d.Limiter.Wait(ctx, 2*chunk); err != nil {
			return false, err
		}
		na, errA := io.ReadFull(fa, ba)
		nb, errB := io.ReadFull(fb, bb)
		if na != nb || !bytes.Equal(ba[:na], bb[:nb]) {
			return false, nil
		}
		if done, same, err := ended(errA, errB); done {
			return same, err
		}
	}
}

// ended reads the errors of one streamed step: more to come, both files at
// their end (the same), or a read error or one file ending first (not).
func ended(errA, errB error) (done, same bool, err error) {
	switch {
	case errA == nil && errB == nil:
		return false, false, nil
	case atEnd(errA) && atEnd(errB):
		return true, true, nil
	}
	return true, false, cmp.Or(readErr(errA), readErr(errB))
}

func atEnd(err error) bool { return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) }

// readErr is err unless it only marks the end of the file.
func readErr(err error) error {
	if atEnd(err) {
		return nil
	}
	return err
}
