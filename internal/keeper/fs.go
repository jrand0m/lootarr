// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"io"
	"io/fs"
	"os"
	"time"
)

// File is an open file the comparison reads.
type File interface {
	io.Reader
	io.ReaderAt
	io.Closer
}

// FS is the file system the keeper reads and deletes in.
type FS interface {
	Lstat(path string) (fs.FileInfo, error)
	SameFile(a, b fs.FileInfo) bool
	Open(path string) (File, error)
	Remove(path string) error
	ReadDir(path string) ([]fs.DirEntry, error)
}

// OS is the local file system.
type OS struct{}

func (OS) Lstat(path string) (fs.FileInfo, error)     { return os.Lstat(path) }
func (OS) SameFile(a, b fs.FileInfo) bool             { return os.SameFile(a, b) }
func (OS) Open(path string) (File, error)             { return os.Open(path) }
func (OS) Remove(path string) error                   { return os.Remove(path) }
func (OS) ReadDir(path string) ([]fs.DirEntry, error) { return os.ReadDir(path) }

// Limiter paces the bytes the comparison reads.
type Limiter interface {
	// Wait returns once n more bytes may be read.
	Wait(ctx context.Context, n int64) error
}

// Pacer is a Limiter holding reads to Rate bytes per second; a rate of 0
// or less does not limit. Time spent idle earns no credit.
type Pacer struct {
	Rate  func() int64
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error

	start time.Time // when the current stretch of reads began
	read  int64     // bytes read since start
}

// Wait sleeps until the bytes read in this stretch, n included, fit the
// rate.
func (p *Pacer) Wait(ctx context.Context, n int64) error {
	rate, now := p.Rate(), p.Now()
	if rate <= 0 {
		return nil
	}
	if p.due(rate).Before(now) {
		p.start, p.read = now, 0
	}
	p.read += n
	return p.Sleep(ctx, p.due(rate).Sub(now))
}

// due is when the bytes read so far are paid for.
func (p *Pacer) due(rate int64) time.Time {
	return p.start.Add(time.Duration(float64(p.read) / float64(rate) * float64(time.Second)))
}

// sleep waits d or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d) // fires at once for d <= 0
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
