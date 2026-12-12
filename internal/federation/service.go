// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/health"
)

// Command names one kind of work the worker runs. Every write to the
// replication tables (except peer transfers and the checksum cache, which
// have their own single writers) is one of these, run on the one worker
// goroutine.
type Command string

// The worker's commands.
const (
	CmdCaptureItem   Command = "capture item"     // compare one library item with its baseline
	CmdReconcile     Command = "reconcile scan"   // capture every library item
	CmdMergeDeltas   Command = "merge deltas"     // join received changes and apply them
	CmdMergeState    Command = "merge state page" // join a page of full documents
	CmdApplyPending  Command = "apply pending"    // retry items the library could not take
	CmdSyncRound     Command = "sync round"       // record a peer's hello, acknowledgements and errors
	CmdCompact       Command = "compact"          // drop tombstones every peer has seen
	CmdForgetPeer    Command = "forget peer"      // stop a lost peer from holding compaction back
	CmdEnqueueSearch Command = "enqueue search"   // queue a first search of a replicated item
	CmdDrainSearch   Command = "drain search"     // release due searches within the pace
	CmdRecordOffer   Command = "record offer"     // keep a "get from peer" offer
	CmdPublishHint   Command = "publish hint"     // replicate where an import came from
	CmdBackfill      Command = "backfill"         // list, mark or clear units to fetch from a peer
)

// ErrStopped is returned for work handed to a service that is not running.
var ErrStopped = errors.New("federation is not running")

// ConfigRef is the health record of the federation's own configuration.
var ConfigRef = domain.IntegrationRef{Type: health.ClassConfig, Key: "federation"}

// Service states.
const (
	stateNew int32 = iota
	stateRunning
	stateStopped
)

type job struct {
	cmd  Command
	fn   func(context.Context) error
	done chan error // nil for posted work
}

// Service is the federation of this node with its peers.
type Service struct {
	d     Deps
	clock Clock

	jobs     chan job
	state    atomic.Int32  // stateNew, stateRunning or stateStopped
	quit     chan struct{} // closed by Stop
	done     chan struct{} // closed when the worker has exited
	cancel   context.CancelFunc
	stopOnce sync.Once
	limit    limiter // inbound requests per peer
	life     context.Context

	// Timer and background work.
	timersMu    sync.Mutex
	pushTimer   Timer
	searchTimer Timer
	peers       map[string]*peerState
	bgMu        sync.Mutex
	bgIdle      *sync.Cond // on bgMu, broadcast when bgN drops to zero
	bgN         int        // background work in flight

	// Owned by the worker goroutine.
	node   identity
	writer *crdt.Writer
	saved  crdt.HLC
	// released are the times of the searches released within the last hour.
	released []time.Time

	// files serves and fetches files (files.go); it has its own writers.
	files fileState
	// shares are the kinds and pairs shared when the config was last read.
	shared shareState
	// fill serialises backfill passes (backfill.go).
	fill backfillState
}

// New builds a stopped service.
func New(d Deps) *Service {
	s := &Service{d: d, clock: d.Clock, jobs: make(chan job, 256), quit: make(chan struct{}), done: make(chan struct{})}
	s.bgIdle = sync.NewCond(&s.bgMu)
	if s.clock == nil {
		s.clock = wallClock{}
	}
	return s
}

// Start opens this node's identity and starts the worker. A configured node
// id that differs from the stored one is refused with a config health error.
func (s *Service) Start(ctx context.Context) error {
	cfg := s.d.Config()
	node, err := openNode(ctx, s.d.Store, cfg, s.clock.Now)
	if err != nil {
		s.d.Health.Fail(ConfigRef, health.ClassConfig, err.Error())
		return err
	}
	seen, err := s.d.Store.Vector(ctx, "")
	if err != nil {
		return err
	}
	s.node, s.saved = node, node.clock.Last()
	s.writer = crdt.NewWriter(node.origin, node.mode, node.clock, vectorOf(seen))
	s.d.Health.OK(ConfigRef)
	wctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.cancel, s.life = cancel, wctx
	go s.loop(wctx)
	s.state.Store(stateRunning)
	s.shared.update(s.currentShares())
	s.reconcileSoon()
	s.backfillSoon()
	return s.do(ctx, CmdDrainSearch, s.armSearch)
}

// Stop ends the worker after the command it is running and stores the clock.
func (s *Service) Stop() {
	s.stopOnce.Do(func() {
		if !s.state.CompareAndSwap(stateRunning, stateStopped) {
			return
		}
		s.stopTimers()
		close(s.quit)
		s.cancel()
		<-s.done
		s.Settle() // no new background work starts once stopped
		s.files.stopDownloader()
		s.saveClock(context.Background())
	})
}

func (s *Service) loop(ctx context.Context) {
	defer close(s.done)
	for {
		select {
		case j := <-s.jobs:
			s.run(ctx, j)
		case <-ctx.Done():
			return
		}
	}
}

func (s *Service) run(ctx context.Context, j job) {
	err := j.fn(ctx)
	s.saveClock(ctx)
	if j.done != nil {
		j.done <- err
		return
	}
	if err != nil {
		s.d.Log.Warn("federation", "command", string(j.cmd), "err", err)
	}
}

// saveClock stores the last stamp issued when it moved.
func (s *Service) saveClock(ctx context.Context) {
	if last := s.node.clock.Last(); last != s.saved {
		if err := s.node.save(ctx, s.d.Store); err != nil {
			s.d.Log.Warn("federation: store clock", "err", err)
			return
		}
		s.saved = last
	}
}

// running reports whether the worker accepts work.
func (s *Service) running() bool { return s.state.Load() == stateRunning }

// do runs fn on the worker and waits for its result.
func (s *Service) do(ctx context.Context, cmd Command, fn func(context.Context) error) error {
	if !s.running() {
		return ErrStopped
	}
	j := job{cmd: cmd, fn: fn, done: make(chan error, 1)}
	select {
	case <-s.quit:
		return ErrStopped
	case <-ctx.Done():
		return ctx.Err()
	case s.jobs <- j:
	}
	select {
	case err := <-j.done:
		return err
	case <-s.quit:
		return ErrStopped
	case <-ctx.Done():
		return ctx.Err()
	}
}

// post hands fn to the worker without waiting; errors are logged.
func (s *Service) post(cmd Command, fn func(context.Context) error) {
	if !s.running() {
		return
	}
	select {
	case <-s.quit:
	case s.jobs <- job{cmd: cmd, fn: fn}:
	}
}

// wallClock is the real clock.
type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now() }

func (wallClock) AfterFunc(d time.Duration, f func()) Timer { return time.AfterFunc(d, f) }
