// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"errors"
	"sync"
	"sync/atomic"
)

// MaxTails bounds the live tails open at once.
const MaxTails = 8

// TailBuffer is how many lines a slow tail may fall behind before lines are
// dropped for it (and counted).
const TailBuffer = 512

// ErrTooManyTails refuses a tail beyond MaxTails.
var ErrTooManyTails = errors.New("too many live log tails are open")

// tails hands new lines to live subscribers; with none open, publishing
// costs one atomic load.
type tails struct {
	n    atomic.Int32
	mu   sync.Mutex
	subs map[*Sub]struct{}
}

// Sub is one live tail.
type Sub struct {
	C       <-chan *Line
	ch      chan *Line
	filter  Filter
	dropped atomic.Uint64
	owner   *tails
	once    sync.Once
}

func (t *tails) active() bool { return t.n.Load() > 0 }

func (t *tails) subscribe(f Filter) (*Sub, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.subs) >= MaxTails {
		return nil, ErrTooManyTails
	}
	if t.subs == nil {
		t.subs = map[*Sub]struct{}{}
	}
	ch := make(chan *Line, TailBuffer)
	s := &Sub{C: ch, ch: ch, filter: f, owner: t}
	t.subs[s] = struct{}{}
	t.n.Store(int32(len(t.subs)))
	return s, nil
}

func (t *tails) publish(l *Line) {
	if !t.active() {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for s := range t.subs {
		if !s.filter.Match(l) {
			continue
		}
		select {
		case s.ch <- l:
		default:
			s.dropped.Add(1)
		}
	}
}

// TakeDropped returns how many lines were dropped since the last call.
func (s *Sub) TakeDropped() uint64 { return s.dropped.Swap(0) }

// Close ends the tail; closing twice is harmless.
func (s *Sub) Close() {
	s.once.Do(func() {
		t := s.owner
		t.mu.Lock()
		delete(t.subs, s)
		t.n.Store(int32(len(t.subs)))
		t.mu.Unlock()
	})
}
