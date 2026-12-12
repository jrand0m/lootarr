// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/store"
)

// Backfill: for each peer with fallback.held automatic, every wanted unit
// (a movie, an episode, an album without files) of a kind shared with it is
// listed once. A pass asks the peer for the listed units in turn while the
// peer transfers running here stay below transfers.maxDownloads: a unit the
// peer holds with files this node's profile accepts is fetched from it, one
// the peer lacks is asked for again later. Passes run at start, after each
// sync round, after each import and when a backfill (re)starts; the list is
// rebuilt hourly, so units that went missing later follow.

// Backfill pacing.
const (
	backfillProbes  = 200                    // units asked for at most per peer and pass
	probeBurst      = 10                     // units asked for at once before the pace applies
	probeGap        = 150 * time.Millisecond // between later questions: below the peer's request limit
	retryUnanswered = time.Minute            // the peer did not answer, or asked to slow down
	backfillRescan  = time.Hour              // how often the wanted units are listed again
	retryPrepare    = time.Minute            // the peer still computes its checksums
	retryAbsent     = 6 * time.Hour          // the peer lacks the unit, or this node refuses it
	retryLostFetch  = time.Hour              // a transfer ended without an import
)

// backfillState serialises passes and remembers when each pair was listed.
type backfillState struct {
	mu      sync.Mutex
	scanned map[sharePair]time.Time
	// arrived is set when an item became wanted here (added locally or
	// replicated): the next pass lists the wanted units again, so the peer
	// is asked before the item's first search.
	arrived atomic.Bool
}

// wantedArrived notes an item added here and runs a pass, unless one is
// due already.
func (s *Service) wantedArrived() {
	if s.fill.arrived.CompareAndSwap(false, true) {
		s.backfillSoon()
	}
}

// backfills reports whether wanted units are fetched from peer.
func (s *Service) backfills(peer string) bool {
	p, ok := s.d.Config().Peers[peer]
	return ok && p.Fallback.Held == policyAutomatic
}

// backfillPairs are the shared (peer, kind) pairs that backfill, by peer.
func (s *Service) backfillPairs() []sharePair {
	_, pairs := s.currentShares()
	var out []sharePair
	for p := range pairs {
		if s.backfills(p.peer) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, comparePairs)
	return out
}

// backfillSoon runs a pass in the background when a peer backfills. The
// check runs on the caller, so the pass reads the settings only when it can
// do something.
func (s *Service) backfillSoon() {
	if !slices.ContainsFunc(slices.Collect(maps.Keys(s.d.Config().Peers)), s.backfills) {
		return
	}
	s.spawn(func(ctx context.Context) { s.warnErr("backfill", s.Backfill(ctx)) })
}

// Backfill runs one pass: experiments start for new pairs, stale lists are
// rebuilt, finished transfers are settled and free slots are filled.
func (s *Service) Backfill(ctx context.Context) error {
	if _, ok := s.Downloader(); !ok {
		return nil
	}
	s.fill.mu.Lock()
	defer s.fill.mu.Unlock()
	pairs := s.backfillPairs()
	if err := s.ensureExperiments(ctx, pairs); err != nil {
		return err
	}
	if s.fill.arrived.Swap(false) {
		clear(s.fill.scanned)
	}
	for _, p := range pairs {
		if err := s.rescanDue(ctx, p); err != nil {
			return err
		}
	}
	if err := s.settleFetching(ctx); err != nil {
		return err
	}
	return s.fillSlots(ctx, pairs)
}

// rescanDue lists the pair's wanted units when its list is older than an hour.
func (s *Service) rescanDue(ctx context.Context, p sharePair) error {
	now := s.clock.Now()
	if at, ok := s.fill.scanned[p]; ok && now.Sub(at) < backfillRescan {
		return nil
	}
	if err := s.rescan(ctx, p); err != nil {
		return err
	}
	if s.fill.scanned == nil {
		s.fill.scanned = map[sharePair]time.Time{}
	}
	s.fill.scanned[p] = now
	return nil
}

// rescan adds the kind's wanted units to the peer's list (fill lock held).
func (s *Service) rescan(ctx context.Context, p sharePair) error {
	units, err := s.wantedUnits(ctx, p.kind)
	if err != nil {
		return err
	}
	return s.do(ctx, CmdBackfill, func(ctx context.Context) error {
		for _, u := range units {
			row := store.FedBackfill{Peer: p.peer, ItemKey: u.key.String(), Unit: u.unit, Kind: string(p.kind), State: store.BackfillPending}
			if err := s.d.Store.AddBackfill(ctx, row); err != nil {
				return err
			}
		}
		return nil
	})
}

// wantedUnits are the kind's units without files in replicated items.
func (s *Service) wantedUnits(ctx context.Context, kind domain.MediaKind) ([]wantedUnit, error) {
	var out []wantedUnit
	add := func(owner domain.ItemRef, unit string, t Target, fileID int64) error {
		if fileID != 0 || s.hasFiles(ctx, t.Item) {
			return nil
		}
		obs, ok, err := s.d.Store.ObservedByLocal(ctx, string(kind), owner.ID)
		if err != nil || !ok {
			return err
		}
		key, err := crdt.ParseItemKey(obs.ItemKey)
		if err == nil {
			out = append(out, wantedUnit{key: key, unit: unit, target: t})
		}
		return nil
	}
	err := s.eachWanted(ctx, kind, add)
	return out, err
}

// eachWanted calls add for every monitored unit of kind: its owner (movie,
// series, artist), unit name, target and file id (0 = unknown or none).
func (s *Service) eachWanted(ctx context.Context, kind domain.MediaKind, add func(domain.ItemRef, string, Target, int64) error) error {
	switch kind {
	case domain.KindMovie:
		return s.d.Movies.Each(ctx, func(m domain.Movie) error {
			if !m.Monitored {
				return nil
			}
			return add(m.Ref(), "", Target{Item: m.Ref()}, m.FileID)
		})
	case domain.KindTV:
		return s.d.TV.EachSeries(ctx, func(sr domain.Series) error { return s.wantedEpisodes(ctx, sr, add) })
	case domain.KindMusic:
		return s.d.Music.EachArtist(ctx, func(a domain.Artist) error { return s.wantedAlbums(ctx, a, add) })
	}
	return nil
}

func (s *Service) wantedEpisodes(ctx context.Context, sr domain.Series, add func(domain.ItemRef, string, Target, int64) error) error {
	eps, err := s.d.TV.Episodes(ctx, sr.ID)
	for _, e := range eps {
		if err == nil && e.Monitored {
			err = add(libraryRef(domain.KindTV, sr.ID), e.Code(), Target{Item: e.Ref()}, e.FileID)
		}
	}
	return err
}

func (s *Service) wantedAlbums(ctx context.Context, a domain.Artist, add func(domain.ItemRef, string, Target, int64) error) error {
	albums, err := s.d.Music.Albums(ctx, a.ID)
	for _, al := range albums {
		if err == nil && al.Monitored {
			err = add(libraryRef(domain.KindMusic, a.ID), al.MBID, Target{Item: al.Ref()}, 0)
		}
	}
	return err
}

// stillWanted is the listed unit's target while this library still lacks
// its files.
func (s *Service) stillWanted(ctx context.Context, b store.FedBackfill) (wantedUnit, bool) {
	key, err := crdt.ParseItemKey(b.ItemKey)
	if err != nil {
		return wantedUnit{}, false
	}
	w, ok, err := s.unitOfKey(ctx, key, b.Unit)
	return w, err == nil && ok && !s.hasFiles(ctx, w.target.Item)
}

// settleFetching closes the units whose transfer ended: imported ones are
// done, failed ones are left to searches, lost ones are listed again.
func (s *Service) settleFetching(ctx context.Context) error {
	rows, err := s.d.Store.BackfillIn(ctx, store.BackfillFetching)
	for _, b := range rows {
		if err != nil {
			break
		}
		var t store.FedTransfer
		var ok bool
		if t, ok, err = s.d.Store.TransferByClient(ctx, peerdl.JobID(b.Peer, b.ItemKey, b.Unit)); err == nil {
			err = s.settle(ctx, b, t, ok)
		}
	}
	return err
}

func (s *Service) settle(ctx context.Context, b store.FedBackfill, t store.FedTransfer, ok bool) error {
	_, wanted := s.stillWanted(ctx, b)
	next, changed := settleOutcome(b, t, ok, wanted, s.clock.Now())
	if !changed {
		return nil
	}
	return s.setBackfill(ctx, next)
}

// settleOutcome is a fetching unit's row given its transfer (ok: it still
// exists) and whether this library still lacks the unit (pure).
func settleOutcome(b store.FedBackfill, t store.FedTransfer, ok, wanted bool, now time.Time) (store.FedBackfill, bool) {
	switch {
	case ok && t.State == string(peerdl.StateFailed):
		b.State = store.BackfillFailed
	case ok && t.State != string(peerdl.StateCompleted), ok && wanted:
		return b, false // still running, or completed and not imported yet
	case !wanted:
		b.State, b.DoneAt = store.BackfillDone, now
	default:
		b.State, b.RetryAt = store.BackfillPending, now.Add(retryLostFetch)
	}
	return b, true
}

func (s *Service) setBackfill(ctx context.Context, b store.FedBackfill) error {
	return s.do(ctx, CmdBackfill, func(ctx context.Context) error { return s.d.Store.SetBackfill(ctx, b) })
}

// fillSlots asks each pair's peer for its due units while slots are free.
func (s *Service) fillSlots(ctx context.Context, pairs []sharePair) error {
	room, err := s.freeSlots(ctx)
	var peers []string
	for _, p := range pairs {
		if !slices.Contains(peers, p.peer) {
			peers = append(peers, p.peer)
		}
	}
	for _, peer := range peers {
		if err != nil || room <= 0 {
			break
		}
		var due []store.FedBackfill
		if due, err = s.d.Store.DueBackfill(ctx, peer, s.clock.Now(), backfillProbes); err == nil {
			room, err = s.askFor(ctx, due, room)
		}
	}
	return err
}

// freeSlots is how many more peer transfers may run now.
func (s *Service) freeSlots(ctx context.Context) (int, error) {
	active, err := s.d.Store.TransfersIn(ctx, string(peerdl.StateQueued), string(peerdl.StateDownloading), string(peerdl.StateStalled))
	return s.d.Config().Transfers.MaxDownloads - len(active), err
}

// askFor asks the peer for the due units until the room is used or the
// peer stops answering; it returns the room left.
func (s *Service) askFor(ctx context.Context, due []store.FedBackfill, room int) (int, error) {
	for i, b := range due {
		if room <= 0 || i >= probeBurst && s.transferClock().Sleep(ctx, probeGap) != nil {
			break
		}
		next, busy, err := s.askOne(ctx, b)
		if err != nil || busy {
			return room, err
		}
		if next.State == store.BackfillFetching {
			room--
		}
	}
	return room, nil
}

// askOne asks the peer for one unit and records the outcome; busy reports
// that the peer did not answer, so the rest waits.
func (s *Service) askOne(ctx context.Context, b store.FedBackfill) (store.FedBackfill, bool, error) {
	w, wanted := s.stillWanted(ctx, b)
	if !wanted {
		return b, false, s.do(ctx, CmdBackfill, func(ctx context.Context) error { return s.d.Store.DeleteBackfill(ctx, b) })
	}
	hr, err := s.peerRelease(ctx, b.Peer, w, 0)
	next, busy := askOutcome(b, err, err == nil && s.fetch(ctx, w, hr), hr.Release.Size, s.clock.Now())
	return next, busy, s.setBackfill(ctx, next)
}

// askOutcome is a unit's row after the peer was asked for it (pure): a
// fetch runs; the peer lacks the unit or this node refuses its copy (asked
// again in 6 h); the peer prepares its checksums (in a minute); the peer
// did not answer (busy: in a minute).
func askOutcome(b store.FedBackfill, err error, fetched bool, size int64, now time.Time) (store.FedBackfill, bool) {
	switch {
	case fetched:
		b.State, b.Size = store.BackfillFetching, size
	case err == nil, errors.Is(err, peerdl.ErrNotFound), errors.Is(err, errRefused):
		b.State, b.RetryAt = store.BackfillAbsent, now.Add(retryAbsent)
	case errors.Is(err, peerdl.ErrPreparing):
		b.State, b.RetryAt = store.BackfillPending, now.Add(retryPrepare)
	default:
		b.State, b.RetryAt = store.BackfillPending, now.Add(retryUnanswered)
		return b, true
	}
	return b, false
}

// backfillImported marks the unit of an imported peer transfer done now.
func (s *Service) backfillImported(ctx context.Context, out domain.ImportOutcome) error {
	t, ok, err := s.importedTransfer(ctx, out)
	if err != nil || !ok {
		return err
	}
	b := store.FedBackfill{Peer: t.Peer, ItemKey: t.ItemKey, Unit: t.Unit, State: store.BackfillDone, Size: t.Size, DoneAt: s.clock.Now()}
	return s.do(ctx, CmdBackfill, func(ctx context.Context) error { return s.d.Store.SetBackfill(ctx, b) })
}

// importedTransfer is the peer transfer behind an import, if any.
func (s *Service) importedTransfer(ctx context.Context, out domain.ImportOutcome) (store.FedTransfer, bool, error) {
	if out.Status != domain.ImportImported || s.d.Queue == nil {
		return store.FedTransfer{}, false, nil
	}
	dl, err := s.d.Queue.Get(ctx, out.DownloadID)
	if err != nil || dl.Downloader != PeerDownloader {
		return store.FedTransfer{}, false, err
	}
	return s.d.Store.TransferByClient(ctx, dl.DownloadID) // none found was removed already: settled later
}
