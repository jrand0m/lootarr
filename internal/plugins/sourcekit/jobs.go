// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package sourcekit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// job is one album being fetched.
type job struct {
	id       string
	name     string
	category string
	folder   string
	state    domain.DownloadState
	size     int64
	done     int64
	err      string
	at       time.Time
	url      string

	// Only the job's own goroutine uses these.
	made bool            // the folder was created: missing now, its storage is away
	got  map[string]bool // files that are complete
}

// retryAfter is how long a fetch waits after the disk failed it.
const retryAfter = 30 * time.Second

// maxFile bounds one fetched file (a hi-res track is well below it).
const maxFile = 2 << 30

// Add starts fetching an album's files into <downloadDir>/<release title>/;
// adding the same album again returns the fetch already under way.
func (s *Source) Add(_ context.Context, req plugin.AddRequest) (string, error) {
	if req.Payload.Kind != "source" || req.Payload.URL == "" {
		return "", plugin.Errorf(plugin.ClassConfig, "a source fetches only its own releases")
	}
	id := fmt.Sprintf("%s-%x", s.key, req.Payload.URL)
	s.mu.Lock()
	if _, ok := s.jobs[id]; ok {
		s.mu.Unlock()
		return id, nil
	}
	j := &job{id: id, name: req.Payload.Name, category: req.Category,
		folder: filepath.Join(s.dir, safeName(req.Payload.Name)), at: time.Now(),
		url: req.Payload.URL, got: map[string]bool{}}
	s.jobs[j.id] = j
	s.start(j)
	s.mu.Unlock()
	return j.id, nil
}

// start runs a job; callers hold s.mu.
func (s *Source) start(j *job) {
	j.state, j.err = domain.StateDownloading, ""
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.finish(j, s.fetch(j))
	}()
}

// safeName keeps a folder name inside the download folder.
func safeName(s string) string {
	s = strings.NewReplacer("/", "-", `\`, "-", "..", ".", ":", "-").Replace(strings.TrimSpace(s))
	if s == "" || s == "." {
		return "album"
	}
	return s
}

func (s *Source) fetch(j *job) error {
	files, err := s.site.Files(s.ctx, j.url)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("the source lists no files for this album")
	}
	var size int64
	for _, f := range files {
		size += f.Size
	}
	s.update(j, func(j *job) { j.size = size })
	if err := j.mkdir(); err != nil {
		return err
	}
	for _, f := range files {
		if j.got[f.Name] {
			continue
		}
		if err := s.fetchOne(j, f); err != nil {
			return err
		}
	}
	return nil
}

// diskError is a failure of the download folder, not of the source.
type diskError struct{ error }

func (e diskError) Unwrap() error { return e.error }

func onDisk(err error) error {
	if err == nil {
		return nil
	}
	return diskError{err}
}

// passes reports a disk failure that may pass: a full disk and missing
// rights do not.
func passes(err error) bool {
	var d diskError
	return errors.As(err, &d) && !errors.Is(err, syscall.ENOSPC) && !errors.Is(err, fs.ErrPermission)
}

type diskWriter struct{ io.Writer }

func (w diskWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	return n, onDisk(err)
}

// mkdir creates the job's folder once: when it is gone later its disk is
// not mounted, and a new one would lie on the wrong disk.
func (j *job) mkdir() error {
	if j.made {
		return nil
	}
	err := os.MkdirAll(j.folder, 0o755)
	j.made = err == nil
	return onDisk(err)
}

func (s *Source) fetchOne(j *job, f FileRef) error {
	dest := filepath.Join(j.folder, safeName(f.Name))
	body, err := s.site.Fetch(s.ctx, f)
	if err != nil {
		return err
	}
	defer body.Close()
	tmp := dest + ".partial"
	out, err := os.Create(tmp)
	if err != nil {
		return onDisk(err)
	}
	n, err := io.Copy(diskWriter{out}, io.LimitReader(body, maxFile))
	if cerr := out.Close(); err == nil {
		err = onDisk(cerr)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return onDisk(err)
	}
	j.got[f.Name] = true
	s.update(j, func(j *job) { j.done += n })
	return nil
}

func (s *Source) update(j *job, fn func(*job)) {
	s.mu.Lock()
	fn(j)
	s.mu.Unlock()
}

func (s *Source) finish(j *job, err error) {
	s.update(j, func(j *job) {
		j.state, j.at = domain.StateCompleted, time.Now()
		switch {
		case passes(err):
			j.state, j.err = domain.StateStalled, err.Error()
		case err != nil:
			j.state, j.err = domain.StateFailed, err.Error()
		}
		j.size = max(j.size, j.done)
	})
}

// List reports every fetch in the categories as a snapshot, and runs those
// again that the disk failed a while ago.
func (s *Source) List(_ context.Context, categories []string) ([]plugin.Snapshot, error) {
	want := map[string]bool{}
	for _, c := range categories {
		want[c] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []plugin.Snapshot
	for _, j := range s.jobs {
		if len(want) > 0 && !want[j.category] {
			continue
		}
		if j.state == domain.StateStalled && time.Since(j.at) >= s.retryAfter {
			s.start(j)
		}
		at := j.at
		progress := 1.0
		if j.state == domain.StateDownloading && j.size > 0 {
			progress = float64(j.done) / float64(j.size)
		}
		out = append(out, plugin.Snapshot{DownloadID: j.id, Name: j.name, Category: j.category, State: j.state, Progress: progress,
			Size: j.size, Downloaded: j.done, SavePath: s.dir, ContentPath: j.folder, LastActivityAt: &at, Error: j.err})
	}
	return out, nil
}

// Remove forgets a fetch and, when asked, deletes its folder.
func (s *Source) Remove(_ context.Context, id string, deleteFiles bool) error {
	s.mu.Lock()
	j, ok := s.jobs[id]
	delete(s.jobs, id)
	s.mu.Unlock()
	if ok && deleteFiles {
		return os.RemoveAll(j.folder)
	}
	return nil
}
