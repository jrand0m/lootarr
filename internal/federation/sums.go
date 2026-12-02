package federation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"sync"

	"github.com/jrand0m/lootarr/internal/store"
)

// The checksum cache: the SHA-256 of a library file a peer asks for is
// computed lazily, by one hashing goroutine, and kept with the file's size
// and modification time; a changed file is hashed again. It is the only
// writer of the cached checksums.

// sumCache queues files to hash; its goroutine runs while the queue is not empty.
type sumCache struct {
	mu      sync.Mutex
	queue   []sumJob
	queued  map[int64]bool
	running int
	peak    int
}

type sumJob struct {
	id   int64
	path string
}

// fileSum is the checksum of the file with cache key id at path. Until it
// is known for the file's current size and mtime, ready is false and the
// file is queued for hashing.
func (s *Service) fileSum(ctx context.Context, id int64, path string) (string, bool, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", false, err
	}
	row, ok, err := s.d.Store.FileSum(ctx, id)
	if err != nil {
		return "", false, err
	}
	if ok && row.Size == fi.Size() && row.MTimeNS == fi.ModTime().UnixNano() {
		return row.SHA256, true, nil
	}
	s.files.sums.enqueue(s, sumJob{id: id, path: path})
	return "", false, nil
}

func (c *sumCache) enqueue(s *Service, j sumJob) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.queued == nil {
		c.queued = map[int64]bool{}
	}
	if c.queued[j.id] {
		return
	}
	c.queued[j.id] = true
	c.queue = append(c.queue, j)
	if c.running == 0 && s.spawn(func(ctx context.Context) { c.drain(ctx, s) }) {
		c.running++
		c.peak = max(c.peak, c.running)
	}
}

// maxRunning is the most hashing goroutines that ran at once.
func (c *sumCache) maxRunning() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.peak
}

func (c *sumCache) drain(ctx context.Context, s *Service) {
	for j, ok := c.next(); ok; j, ok = c.next() {
		s.warnErr("checksum", c.hash(ctx, s.d.Store, s.clock, j))
		c.mu.Lock()
		delete(c.queued, j.id)
		c.mu.Unlock()
	}
}

// next takes the next job; the goroutine ends when there is none.
func (c *sumCache) next() (sumJob, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.queue) == 0 {
		c.running--
		return sumJob{}, false
	}
	j := c.queue[0]
	c.queue = c.queue[1:]
	return j, true
}

// hash reads the file once and stores its checksum, unless the file
// changed while it was read.
func (c *sumCache) hash(ctx context.Context, repo store.Federation, clock Clock, j sumJob) error {
	f, err := os.Open(j.path)
	if err != nil {
		return err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	after, err := os.Stat(j.path)
	if err != nil || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return err
	}
	return repo.PutFileSum(ctx, store.FedFileSum{FileID: j.id, Size: before.Size(), MTimeNS: before.ModTime().UnixNano(),
		SHA256: hex.EncodeToString(h.Sum(nil)), ComputedAt: clock.Now()})
}

// spawn runs fn on its own goroutine while the service runs; Stop and
// Settle wait for it. It reports whether fn was started.
func (s *Service) spawn(fn func(context.Context)) bool {
	s.bgMu.Lock()
	defer s.bgMu.Unlock()
	if !s.running() {
		return false
	}
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		fn(s.life)
	}()
	return true
}
