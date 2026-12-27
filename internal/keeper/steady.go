// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"path/filepath"

	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/store"
)

// The regular rules: each sync judges every torrent a client lists with
// lifecycle.Decide and removes the ones lootarr is done with.

// clientRun is one client's pass of the rules: the comparison allowance,
// the client's settings and the files its listed torrents use.
type clientRun struct {
	p        *pass
	settings lifecycle.ClientSettings
	inUse    map[string]int // absolute path → listed torrents with that file
}

// newClientRun reads a client's records and the files they use.
func (s *Service) newClientRun(ctx context.Context, p *pass, r reached) ([]store.TorrentRecord, clientRun, error) {
	recs, err := s.d.Torrents.ByClient(ctx, string(r.c.Key))
	run := clientRun{p: p, settings: r.settings, inUse: map[string]int{}}
	for _, rec := range recs {
		if rec.InClient {
			for _, f := range rec.Files {
				run.inUse[filepath.Join(rec.SavePath, f.Path)]++
			}
		}
	}
	return recs, run, err
}

// steady applies the regular rules to one client's torrents.
func (s *Service) steady(ctx context.Context, p *pass, r reached, idx downloadIndex) error {
	recs, run, err := s.newClientRun(ctx, p, r)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if rec.Plan == nil && s.waits(rec.SavePath) == nil && !s.d.Paused(r.c.Key, rec.InfoHash) {
			s.warn("apply the torrent rules", s.steadyOne(ctx, run, rec, idx.of(rec.Client, rec.InfoHash)), "torrent", rec.Name)
		}
	}
	return nil
}

// steadyOne judges one torrent and removes it when the rules say so; one
// the rules leave may still be a repeat download. The identity check runs
// whenever the rules reach it (its cache makes a repeat cheap), so a
// library change is seen at the next sync.
func (s *Service) steadyOne(ctx context.Context, run clientRun, rec store.TorrentRecord, ds []store.StoredDownload) error {
	t := s.torrentOf(rec, ds)
	now, cs := s.d.Now(), run.settings
	d := lifecycle.Decide(t, cs, now)
	if d.Action == lifecycle.ActCheck {
		t.Files = s.check(ctx, run.p, rec, ids(ds), d.Cause)
		t.Verdict = lifecycle.Judge(t.Files)
		d = lifecycle.Decide(t, cs, now)
	}
	if d.Action == lifecycle.ActLeave {
		return s.repeatOne(ctx, run, rec, t, ds)
	}
	givenUp := d.Action == lifecycle.ActRemoveGivenUp
	if removing := givenUp || d.Action == lifecycle.ActRemoveImported; !removing || !filesKnown(rec) {
		return nil
	}
	disp := lifecycle.Dispose(t.Files, givenUp, s.d.Roots(), rec.SavePath)
	if disp.Mode == lifecycle.ModeKeep {
		return nil
	}
	s.warnInLibrary(rec, disp)
	return s.remove(ctx, rec, newPlan(d, disp, ds[len(ds)-1].ID, ByAutomation, now), ids(ds))
}

// torrentOf is a record with what the rules need; the verdict is left out
// so the rules ask for the identity check whenever they reach it.
func (s *Service) torrentOf(rec store.TorrentRecord, ds []store.StoredDownload) lifecycle.Torrent {
	t := lifecycle.Torrent{Record: lifecycle.Record{ID: rec.ID, Client: rec.Client, InfoHash: rec.InfoHash, Name: rec.Name,
		Category: rec.Category, SavePath: rec.SavePath, Size: rec.Size, Phase: rec.Phase, CompletedOn: rec.CompletedOn,
		Private: rec.Private, Trackers: rec.Trackers, Ratio: rec.Ratio, SeedingTime: rec.SeedingTime}}
	if rec.DownloadID == 0 {
		return t // not grabbed by lootarr (or re-added by hand)
	}
	for _, d := range ds {
		t.Downloads = append(t.Downloads, lifecycle.DownloadView{ID: d.ID, State: d.State, Held: d.OnHold(),
			KindActive: s.d.Modes.Active(d.Kind), GrabbedAt: d.AddedAt, Items: d.LinkedItems()})
	}
	return t
}

// check runs the identity check the rules asked for: a given-up torrent
// loses every file the library does not share, so only that is looked for;
// otherwise contents are compared and the verdict is cached.
func (s *Service) check(ctx context.Context, p *pass, rec store.TorrentRecord, downloads []int64, cause string) []lifecycle.FileVerdict {
	if cause == lifecycle.CauseGivenUp {
		return s.identify(ctx, p, rec, downloads, checkStat)
	}
	files := s.identify(ctx, p, rec, downloads, checkFull)
	s.warn("cache a torrent's identity check", s.d.Torrents.SetVerdict(ctx, rec.ID, lifecycle.Judge(files), files, s.d.Now()),
		"torrent", rec.Name)
	return files
}

// filesKnown reports a torrent whose files the archive knows; one still
// waiting for its metadata has none on disk.
func filesKnown(rec store.TorrentRecord) bool {
	return len(rec.Files) > 0 || rec.Phase == lifecycle.PhaseNoMetadata
}

// warnInLibrary warns when a client saves a torrent inside the library: its
// files stay, only the torrent goes.
func (s *Service) warnInLibrary(rec store.TorrentRecord, disp lifecycle.Disposal) {
	roots := s.d.Roots()
	for _, f := range disp.Kept {
		if underAny(filepath.Join(rec.SavePath, f.Path), roots) {
			s.d.Log.Warn("the client saves this torrent inside the library: its files stay", "torrent", rec.Name,
				"client", rec.Client, "savePath", rec.SavePath)
			return
		}
	}
}
