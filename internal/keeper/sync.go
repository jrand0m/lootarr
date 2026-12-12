// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// maxMetadata is the largest .torrent file the archive keeps.
const maxMetadata = 8 << 20

// allStates are every download state: the rules look at every download of
// a torrent, removed ones included.
var allStates = []domain.DownloadState{domain.StateQueued, domain.StateDownloading, domain.StateStalled,
	domain.StateCompleted, domain.StateImportPending, domain.StateImporting, domain.StateImportBlocked,
	domain.StateImported, domain.StateFailed, domain.StateRemoved}

// hashKey names a torrent on a client.
type hashKey struct {
	client domain.ObjectKey
	hash   string
}

// downloadIndex holds lootarr's downloads by client and lower-case hash,
// oldest first.
type downloadIndex map[hashKey][]store.StoredDownload

func (x downloadIndex) of(client, hash string) []store.StoredDownload {
	return x[hashKey{domain.ObjectKey(client), strings.ToLower(hash)}]
}

// ids are the downloads' ids, the latest first.
func ids(ds []store.StoredDownload) []int64 {
	out := make([]int64, len(ds))
	for i, d := range ds {
		out[len(ds)-1-i] = d.ID
	}
	return out
}

// reached is a client the sync listed this run, with its settings.
type reached struct {
	c        queue.Downloader
	settings lifecycle.ClientSettings
}

// Sync is the lifecycle sync: it archives what every client lists, resumes
// removals in progress and applies the regular rules. A client that cannot
// be reached is skipped: nothing of it is written or removed.
func (s *Service) Sync(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.d.Config()
	idx, err := s.index(ctx)
	if err != nil {
		return err
	}
	var errs []error
	var ok []reached
	for _, c := range s.d.Clients() {
		r, listed, err := s.syncClient(ctx, c, cfg, idx)
		errs = append(errs, err)
		if listed {
			ok = append(ok, r)
		}
	}
	s.supersede(ctx, idx)
	s.refreshShelf(ctx)
	p := &pass{budget: cfg.CompareBudget}
	errs = append(errs, s.resume(ctx, ok, idx))
	for _, r := range ok {
		errs = append(errs, s.steady(ctx, p, r, idx))
	}
	return errors.Join(errs...)
}

// index reads every download of lootarr by client and hash.
func (s *Service) index(ctx context.Context) (downloadIndex, error) {
	all, err := s.d.Downloads.Downloads(ctx, allStates...)
	out := downloadIndex{}
	for _, d := range all {
		k := hashKey{d.Downloader, strings.ToLower(d.DownloadID)}
		out[k] = append(out[k], d)
	}
	return out, err
}

// syncClient archives one client's torrents; listed is false when the
// client reports no torrents or could not be reached.
func (s *Service) syncClient(ctx context.Context, c queue.Downloader, cfg config.TorrentLifecycle, idx downloadIndex) (reached, bool, error) {
	arch, ok := plugin.As[plugin.Archiver](c.Impl)
	if !ok {
		s.health.update(c.Key, func(h *clientHealth) { h.supported = false })
		return reached{}, false, nil
	}
	snaps, err := c.Impl.List(ctx, nil)
	if err != nil {
		s.d.Log.Warn("torrent sync: client not reached", "client", c.Key, "err", err)
		s.health.update(c.Key, func(h *clientHealth) { h.supported, h.lastError = true, err.Error() })
		return reached{}, false, nil
	}
	if err := s.archive(ctx, c.Key, snaps, idx); err != nil {
		return reached{}, false, err
	}
	s.exportMetadata(ctx, c, arch, snaps, cfg.ExportsPerRun)
	r := reached{c: c, settings: s.settings(ctx, c, cfg)}
	now := s.d.Now().UTC()
	s.health.update(c.Key, func(h *clientHealth) {
		h.supported, h.lastSync, h.lastError, h.archived, h.backfilled = true, &now, "", len(snaps), true
	})
	return r, true, nil
}

// settings are a client's lifecycle settings, its own seeding limit read
// from the client.
func (s *Service) settings(ctx context.Context, c queue.Downloader, cfg config.TorrentLifecycle) lifecycle.ClientSettings {
	eff := cfg.Effective(c.Key)
	var limit time.Duration
	if r, ok := plugin.As[plugin.SetupReader](c.Impl); ok {
		setup, err := r.Setup(ctx)
		s.warn("read the client's seeding limit", err, "client", c.Key)
		limit = setup.SeedingTimeLimit
	}
	s.health.update(c.Key, func(h *clientHealth) { h.clientWait = limit })
	return lifecycle.ClientSettings{Supported: true, AutoRemove: eff.AutoRemove, KeepSeeding: eff.KeepSeeding,
		SeedQueueLimit: eff.SeedQueueLimit.Resolve(limit), RemoveRedundant: eff.RemoveRedundant,
		KindCategories: kindCategories(c), SeedRules: seedRules(cfg.SeedRules)}
}

// archive records what a client lists, marks what it stopped listing as
// gone and links the records to lootarr's downloads.
func (s *Service) archive(ctx context.Context, key domain.ObjectKey, snaps []plugin.Snapshot, idx downloadIndex) error {
	now := s.d.Now()
	seen := make([]store.TorrentSeen, len(snaps))
	hashes := make([]string, len(snaps))
	for i, sn := range snaps {
		seen[i] = seenOf(sn)
		hashes[i] = seen[i].InfoHash
	}
	if _, err := s.d.Torrents.Upsert(ctx, string(key), seen, now); err != nil {
		return err
	}
	if _, err := s.d.Torrents.MarkGone(ctx, string(key), hashes, now.Add(-s.d.MissingGrace)); err != nil {
		return err
	}
	return s.link(ctx, key, idx, now)
}

// seenOf is a snapshot as the archive records it.
func seenOf(sn plugin.Snapshot) store.TorrentSeen {
	m, _ := lifecycle.ParseMagnet(sn.Magnet) // a magnet that does not parse is kept without trackers
	return store.TorrentSeen{InfoHash: strings.ToLower(sn.DownloadID), Name: sn.Name, Category: sn.Category,
		Magnet: sn.Magnet, SavePath: sn.SavePath, Size: sn.Size, Private: sn.Private, Trackers: lifecycle.Origins(m.Trackers),
		Phase: lifecycle.PhaseOf(sn), CompletedOn: sn.CompletedOn, Ratio: sn.Ratio, SeedingTime: sn.SeedingTime}
}

// link links each listed record to the latest of lootarr's downloads of its
// hash. A record without a link gets one when it is new or a download of it
// is live: a torrent re-added by hand after lootarr was done with it (the
// archive then dropped its link) is not lootarr's.
func (s *Service) link(ctx context.Context, key domain.ObjectKey, idx downloadIndex, now time.Time) error {
	recs, err := s.d.Torrents.ByClient(ctx, string(key))
	for _, r := range recs {
		ds := idx.of(r.Client, r.InfoHash)
		if len(ds) == 0 || r.DownloadID == ds[len(ds)-1].ID || !linkable(r, ds, now) {
			continue
		}
		err = errors.Join(err, s.d.Torrents.Link(ctx, r.ID, ds[len(ds)-1].ID))
	}
	return err
}

// linkable reports a record that may be linked to lootarr's downloads.
func linkable(r store.TorrentRecord, ds []store.StoredDownload, now time.Time) bool {
	return r.DownloadID != 0 || r.FirstSeen.UnixMilli() >= now.UnixMilli() || anyLive(ds)
}

func anyLive(ds []store.StoredDownload) bool {
	for _, d := range ds {
		if d.State != domain.StateRemoved {
			return true
		}
	}
	return false
}

// exportMetadata stores the .torrent bytes of up to limit records that lack
// them, oldest first, skipping torrents whose metadata has not arrived.
func (s *Service) exportMetadata(ctx context.Context, c queue.Downloader, arch plugin.Archiver, snaps []plugin.Snapshot, limit int) {
	if limit <= 0 {
		return
	}
	bySnap := map[string]plugin.Snapshot{}
	waiting := 0
	for _, sn := range snaps {
		bySnap[strings.ToLower(sn.DownloadID)] = sn
		waiting += btoi(sn.NoMetadata)
	}
	recs, err := s.d.Torrents.MissingMetadata(ctx, string(c.Key), limit+waiting)
	s.warn("list torrents without metadata", err, "client", c.Key)
	for _, r := range recs {
		sn, ok := bySnap[r.InfoHash]
		if !ok || sn.NoMetadata {
			continue
		}
		if limit--; limit < 0 {
			return
		}
		s.exportOne(ctx, c, arch, r, sn)
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// exportOne fetches one torrent's .torrent bytes and stores them with its
// files; a client that cannot export lists the files instead.
func (s *Service) exportOne(ctx context.Context, c queue.Downloader, arch plugin.Archiver, r store.TorrentRecord, sn plugin.Snapshot) {
	b, err := arch.ExportTorrent(ctx, sn.DownloadID)
	switch {
	case errors.Is(err, plugin.ErrUnsupported):
		s.withoutMetadata(ctx, c, r, sn, store.MetaUnsupported)
	case err != nil:
		s.warn("export a torrent", err, "client", c.Key, "torrent", r.Name)
	case len(b) > maxMetadata:
		s.withoutMetadata(ctx, c, r, sn, store.MetaTooLarge)
	case b != nil:
		s.storeMetadata(ctx, r, b)
	}
}

// storeMetadata keeps a torrent's .torrent bytes and the files they name.
func (s *Service) storeMetadata(ctx context.Context, r store.TorrentRecord, b []byte) {
	meta, err := lifecycle.ParseMetainfo(b)
	if err != nil {
		s.warn("read an exported torrent", err, "torrent", r.Name)
		return
	}
	err = s.d.Torrents.PutMetadata(ctx, r.ID, b, r.Private || meta.Private, s.d.Now())
	s.warn("store a torrent's metadata", errors.Join(err, s.d.Torrents.SetFiles(ctx, r.ID, meta.Files)), "torrent", r.Name)
}

// withoutMetadata records why a torrent has no .torrent bytes and takes its
// files from the client's list.
func (s *Service) withoutMetadata(ctx context.Context, c queue.Downloader, r store.TorrentRecord, sn plugin.Snapshot, st store.MetadataState) {
	err := s.d.Torrents.SetMetadataState(ctx, r.ID, st)
	if files := s.clientFiles(ctx, c, sn.DownloadID); len(files) > 0 {
		err = errors.Join(err, s.d.Torrents.SetFiles(ctx, r.ID, files))
	}
	s.warn("record a torrent without metadata", err, "torrent", r.Name)
}

// resume carries on the removals a crash or a client failure interrupted,
// on the clients reached this run.
func (s *Service) resume(ctx context.Context, ok []reached, idx downloadIndex) error {
	recs, err := s.d.Torrents.Pending(ctx)
	if err != nil {
		return err
	}
	live := map[string]bool{}
	for _, r := range ok {
		live[string(r.c.Key)] = true
	}
	for _, rec := range recs {
		if !live[rec.Client] {
			continue
		}
		p, err := decodePlan(rec.Plan)
		if err == nil {
			err = s.carryOut(ctx, rec, p, ids(idx.of(rec.Client, rec.InfoHash)))
		}
		s.warn("resume a torrent removal", err, "torrent", rec.Name)
	}
	return nil
}

// warn logs a failed step that does not stop the run.
func (s *Service) warn(what string, err error, args ...any) {
	if err != nil {
		s.d.Log.Warn(what, append(args, "err", err)...)
	}
}
