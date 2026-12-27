// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package diskcall asks the file system questions it may never answer. A
// call on a dead network mount can block for hours and cannot be cancelled,
// so every call gets a time limit and a path has at most one call open: asks
// about a path whose call is overdue are refused at once.
package diskcall

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"
)

// Timeout is how long the shared caller waits for an answer.
const Timeout = 10 * time.Second

// ErrNoAnswer: the file system did not answer in time.
var ErrNoAnswer = errors.New("the storage does not answer")

// Shared is the process's caller: one open call per path across all modules.
var Shared = New(Timeout)

// Calls bounds file-system calls.
type Calls struct {
	limit time.Duration
	mu    sync.Mutex
	open  map[string]*call
}

type call struct {
	done chan struct{}
	due  time.Time
}

// New returns a caller that waits up to limit for each answer.
func New(limit time.Duration) *Calls { return &Calls{limit: limit, open: map[string]*call{}} }

// Ask runs fn, which reads path, and returns its answer; ErrNoAnswer when it
// takes too long, or when an earlier call for the path is already overdue.
func Ask[T any](ctx context.Context, c *Calls, path string, fn func() T) (T, error) {
	answer := new(T)
	if err := c.do(ctx, path, func() { *answer = fn() }); err != nil {
		var none T // the late answer may still be written
		return none, err
	}
	return *answer, nil
}

func (c *Calls) do(ctx context.Context, path string, fn func()) error {
	for {
		cur, mine := c.start(path, fn)
		if err := wait(ctx, cur); err != nil || mine {
			return err
		}
	}
}

// start opens the call for path, or returns the one already open.
func (c *Calls) start(path string, fn func()) (cur *call, mine bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cur := c.open[path]; cur != nil {
		return cur, false
	}
	cur = &call{done: make(chan struct{}), due: time.Now().Add(c.limit)}
	c.open[path] = cur
	go func() {
		fn()
		c.mu.Lock()
		delete(c.open, path)
		c.mu.Unlock()
		close(cur.done)
	}()
	return cur, true
}

func wait(ctx context.Context, cur *call) error {
	late := time.NewTimer(time.Until(cur.due))
	defer late.Stop()
	select {
	case <-cur.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-late.C:
		return ErrNoAnswer
	}
}

// ErrNotDir: the path is not a folder.
var ErrNotDir = errors.New("not a folder")

// Dir returns nil when path is a folder lootarr can see.
func Dir(path string) error {
	st, err := stat(path)
	if err == nil && !st.IsDir() {
		return ErrNotDir
	}
	return err
}

// Exists reports whether something is at path.
func Exists(path string) bool {
	_, err := stat(path)
	return err == nil
}

func stat(path string) (os.FileInfo, error) {
	type answer struct {
		info os.FileInfo
		err  error
	}
	a, err := Ask(context.Background(), Shared, path, func() answer {
		st, err := os.Stat(path)
		return answer{st, err}
	})
	return a.info, errors.Join(err, a.err)
}
