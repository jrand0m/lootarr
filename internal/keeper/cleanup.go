// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// The cleanup: the torrents a client lists now, sorted into four groups the
// owner confirms one at a time. It is the only way a torrent lootarr did not
// grab ever leaves its client.

// Outcomes of one torrent of a confirmed group.
const (
	OutcomeRemoved          = "removed"
	OutcomeRemovedKeptFiles = "removed-kept-files"
	OutcomeKept             = "kept"
	OutcomeFailed           = "failed"
)

// cleanupGroups are the groups the cleanup confirms, with the reason a
// removal records.
var cleanupGroups = map[lifecycle.GroupKey]string{
	lifecycle.GroupImportedStopped:   "imported and stopped",
	lifecycle.GroupGivenUp:           "lootarr gave up on this download",
	lifecycle.GroupStuckUntracked:    "stuck in the client",
	lifecycle.GroupFinishedUntracked: "finished, and the library holds its files",
}

// CleanupChanged refuses a confirmation whose removable count is not the
// one the owner saw; Removable is the count now.
type CleanupChanged struct{ Removable int }

func (c CleanupChanged) Error() string {
	return fmt.Sprintf("the group changed: %d torrents are removable now", c.Removable)
}

// CleanupExcluded counts the torrents the cleanup leaves out.
type CleanupExcluded struct {
	KeepSeeding int `json:"keepSeeding"`
	Held        int `json:"held"`
}

// CleanupView is a client's torrents in the cleanup's groups.
type CleanupView struct {
	Client    string            `json:"client"`
	CheckedAt time.Time         `json:"checkedAt"`
	Checking  int               `json:"checking"`
	Groups    []lifecycle.Group `json:"groups"`
	Excluded  CleanupExcluded   `json:"excluded"`
}

// groupJSON and memberJSON are the API's shape of a group and a member.
type groupJSON struct {
	Key           lifecycle.GroupKey `json:"key"`
	Count         int                `json:"count"`
	Size          int64              `json:"size"`
	Removable     int                `json:"removable"`
	RemovableSize int64              `json:"removableSize"`
	Kept          int                `json:"kept"`
	Members       []memberJSON       `json:"members"`
}

type memberJSON struct {
	TorrentID int64             `json:"torrentId"`
	Name      string            `json:"name"`
	Size      int64             `json:"size"`
	Phase     lifecycle.Phase   `json:"phase"`
	Verdict   lifecycle.Verdict `json:"verdict"`
	Removable bool              `json:"removable"`
	Why       string            `json:"why"`
	Delete    int               `json:"delete"`
	Keep      int               `json:"keep"`
	Waiting   bool              `json:"waiting,omitempty"`
}

// MarshalJSON writes the view in the API's shape.
func (v CleanupView) MarshalJSON() ([]byte, error) {
	type plain CleanupView
	groups := make([]groupJSON, len(v.Groups))
	for i, g := range v.Groups {
		groups[i] = groupJSON{Key: g.Key, Count: g.Count, Size: g.Size, Removable: g.Removable,
			RemovableSize: g.RemovableSize, Kept: g.Kept, Members: make([]memberJSON, len(g.Members))}
		for j, m := range g.Members {
			groups[i].Members[j] = memberJSON(m)
		}
	}
	return json.Marshal(struct {
		plain
		Groups []groupJSON `json:"groups"`
	}{plain(v), groups})
}

// CleanupOutcome is what a confirmation did to one torrent.
type CleanupOutcome struct {
	TorrentID    int64  `json:"torrentId"`
	Name         string `json:"name"`
	Outcome      string `json:"outcome"`
	Why          string `json:"why"`
	FilesRemoved int    `json:"filesRemoved"`
	FilesKept    int    `json:"filesKept"`
}

// CleanupResult answers a confirmation per torrent, with totals.
type CleanupResult struct {
	Results []CleanupOutcome `json:"results"`
	Removed int              `json:"removed"`
	Kept    int              `json:"kept"`
	Failed  int              `json:"failed"`
}

func (r *CleanupResult) add(o CleanupOutcome) {
	r.Results = append(r.Results, o)
	switch o.Outcome {
	case OutcomeRemoved, OutcomeRemovedKeptFiles:
		r.Removed++
	case OutcomeKept:
		r.Kept++
	default:
		r.Failed++
	}
}

// survey is a client's listed torrents as the cleanup sees them now.
type survey struct {
	c       queue.Downloader
	arch    plugin.Archiver
	snaps   map[string]plugin.Snapshot // by lower-case hash
	recs    map[int64]store.TorrentRecord
	ds      map[int64][]store.StoredDownload // lootarr's downloads of each record, oldest first
	cleanup lifecycle.Cleanup
}

// Cleanup sorts the torrents a client lists now into the cleanup's groups.
// Verdicts come from the cache; check runs the pending identity checks now,
// within one run's comparison budget.
func (s *Service) Cleanup(ctx context.Context, client domain.ObjectKey, check bool) (CleanupView, error) {
	var p *pass
	if check {
		p = &pass{budget: s.d.Config().CompareBudget}
	}
	sv, err := s.survey(ctx, client, p)
	if err != nil {
		return CleanupView{}, err
	}
	return CleanupView{Client: string(client), CheckedAt: s.d.Now().UTC(), Checking: sv.cleanup.Checking,
		Groups: sv.cleanup.Groups, Excluded: CleanupExcluded{KeepSeeding: sv.cleanup.KeptSeeding, Held: sv.cleanup.Held}}, nil
}

// survey lists the client and judges what it lists; p, when set, checks
// the torrents without a verdict.
func (s *Service) survey(ctx context.Context, client domain.ObjectKey, p *pass) (survey, error) {
	c, ok := s.client(client)
	if !ok {
		return survey{}, ErrUnavailable
	}
	arch, _ := plugin.As[plugin.Archiver](c.Impl) // client answers only clients that archive
	snaps, err := c.Impl.List(ctx, nil)
	if err != nil {
		return survey{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	idx, err := s.index(ctx)
	if err != nil {
		return survey{}, err
	}
	recs, err := s.d.Torrents.ByClient(ctx, string(client))
	if err != nil {
		return survey{}, err
	}
	sv := survey{c: c, arch: arch, snaps: map[string]plugin.Snapshot{}, recs: map[int64]store.TorrentRecord{},
		ds: map[int64][]store.StoredDownload{}}
	for _, sn := range snaps {
		sv.snaps[strings.ToLower(sn.DownloadID)] = sn
	}
	ts := s.judgeListed(ctx, &sv, recs, idx, p)
	sv.cleanup = lifecycle.Groups(ts, s.settings(ctx, c, s.d.Config()), s.d.Roots(), s.d.Now())
	return sv, nil
}

// judgeListed is the listed records as the rules see them.
func (s *Service) judgeListed(ctx context.Context, sv *survey, recs []store.TorrentRecord, idx downloadIndex, p *pass) []lifecycle.Torrent {
	byItem := itemIndex(idx)
	var ts []lifecycle.Torrent
	for _, rec := range recs {
		if _, ok := sv.snaps[rec.InfoHash]; !ok {
			continue
		}
		ds := idx.of(rec.Client, rec.InfoHash)
		sv.recs[rec.ID], sv.ds[rec.ID] = rec, ds
		t := s.torrentOf(rec, ds)
		t.Verdict, t.Files = rec.Verdict, rec.VerdictFiles
		if p != nil && s.waits(rec.SavePath) == nil && unchecked(t.Verdict) && filesKnown(rec) {
			t.Files = s.check(ctx, p, rec, ids(ds), "")
			t.Verdict = lifecycle.Judge(t.Files)
		}
		t.Outdone = s.outdone(ctx, t, byItem)
		ts = append(ts, t)
	}
	return ts
}

// unchecked reports a verdict the identity check has still to give.
func unchecked(v lifecycle.Verdict) bool {
	return v == lifecycle.VerdictNone || v == lifecycle.VerdictChecking
}

// itemIndex holds lootarr's downloads by linked item.
func itemIndex(idx downloadIndex) map[domain.ItemRef][]store.StoredDownload {
	out := map[domain.ItemRef][]store.StoredDownload{}
	for _, ds := range idx {
		for _, d := range ds {
			for _, it := range d.LinkedItems() {
				out[it] = append(out[it], d)
			}
		}
	}
	return out
}

// outdone reports a grabbed torrent each of whose items has a library file
// imported from a download grabbed after the torrent's latest download.
func (s *Service) outdone(ctx context.Context, t lifecycle.Torrent, byItem map[domain.ItemRef][]store.StoredDownload) bool {
	if len(t.Downloads) == 0 {
		return false
	}
	latest := t.Downloads[len(t.Downloads)-1].GrabbedAt
	items := 0
	for _, d := range t.Downloads {
		for _, it := range d.Items {
			if !s.laterImport(ctx, byItem[it], latest) {
				return false
			}
			items++
		}
	}
	return items > 0
}

// laterImport reports a download grabbed after a time that brought a file
// still in the library.
func (s *Service) laterImport(ctx context.Context, ds []store.StoredDownload, after time.Time) bool {
	for _, d := range ds {
		if d.AddedAt.After(after) && s.inLibrary(ctx, d.ID) {
			return true
		}
	}
	return false
}

// inLibrary reports a download whose import brought a file still in the
// library.
func (s *Service) inLibrary(ctx context.Context, downloadID int64) bool {
	imports, err := s.d.Library.ImportsOfDownload(ctx, downloadID)
	s.warn("read the imports of a download", err, "download", downloadID)
	for _, imp := range imports {
		if _, ok, _ := s.d.Library.File(ctx, imp.FileID); ok {
			return true
		}
	}
	return false
}

// ConfirmCleanup removes the removable torrents of a group (only those
// listed in only, when given), after checking that their count is still
// the expected one. Each torrent's magnet and metadata are stored first and
// its files checked again; the owner is the one removing.
func (s *Service) ConfirmCleanup(ctx context.Context, client domain.ObjectKey, group lifecycle.GroupKey, expect int,
	only []int64) (CleanupResult, error) {
	reason, ok := cleanupGroups[group]
	if !ok {
		return CleanupResult{}, ErrUnknownGroup
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sv, err := s.survey(ctx, client, nil)
	if err != nil {
		return CleanupResult{}, err
	}
	members := removable(sv.cleanup, group, only)
	if len(members) != expect {
		return CleanupResult{}, CleanupChanged{Removable: len(members)}
	}
	for _, m := range members {
		if err := s.waits(sv.recs[m.TorrentID].SavePath); err != nil {
			return CleanupResult{}, err
		}
	}
	p := &pass{budget: s.d.Config().CompareBudget}
	res := CleanupResult{Results: []CleanupOutcome{}}
	for _, m := range members {
		res.add(s.confirmOne(ctx, sv, p, group, reason, sv.recs[m.TorrentID]))
	}
	s.d.Log.Info("torrent cleanup confirmed", "client", client, "group", group, "removed", res.Removed, "kept", res.Kept,
		"failed", res.Failed)
	return res, nil
}

// removable are a group's removable members, limited to only when given.
func removable(c lifecycle.Cleanup, group lifecycle.GroupKey, only []int64) []lifecycle.Member {
	var out []lifecycle.Member
	for _, g := range c.Groups {
		for _, m := range g.Members {
			if g.Key == group && m.Removable && (len(only) == 0 || slices.Contains(only, m.TorrentID)) {
				out = append(out, m)
			}
		}
	}
	return out
}

// confirmOne archives, re-checks and removes one torrent of a confirmed
// group.
func (s *Service) confirmOne(ctx context.Context, sv survey, p *pass, group lifecycle.GroupKey, reason string,
	rec store.TorrentRecord) CleanupOutcome {
	out := CleanupOutcome{TorrentID: rec.ID, Name: rec.Name}
	rec, why := s.archiveFirst(ctx, sv, rec)
	if why != "" {
		return kept(out, why)
	}
	ds := sv.ds[rec.ID]
	givenUp := group == lifecycle.GroupGivenUp || group == lifecycle.GroupStuckUntracked
	cause := ""
	if givenUp {
		cause = lifecycle.CauseGivenUp // only the library's own files matter
	}
	disp := lifecycle.Dispose(s.check(ctx, p, rec, ids(ds), cause), givenUp, s.d.Roots(), rec.SavePath)
	if disp.Mode == lifecycle.ModeKeep {
		return kept(out, disp.Why)
	}
	plan := newPlan(lifecycle.Decision{Cause: lifecycle.CauseCleanup, Reason: reason}, disp, liveDownload(rec, ds), ByUser, s.d.Now())
	if err := s.remove(ctx, rec, plan, ids(ds)); err != nil {
		out.Outcome, out.Why = OutcomeFailed, err.Error()
		return out
	}
	return s.outcomeOf(ctx, out)
}

func kept(o CleanupOutcome, why string) CleanupOutcome {
	o.Outcome, o.Why = OutcomeKept, why
	return o
}

// archiveFirst stores a torrent's magnet and metadata when the archive
// lacks them, and answers why it must stay: no magnet (it could not come
// back) or no file list yet.
func (s *Service) archiveFirst(ctx context.Context, sv survey, rec store.TorrentRecord) (store.TorrentRecord, string) {
	sn := sv.snaps[rec.InfoHash]
	if rec.Magnet == "" || rec.Metadata == store.MetaNone {
		_, err := s.d.Torrents.Upsert(ctx, string(sv.c.Key), []store.TorrentSeen{seenOf(sn)}, s.d.Now())
		s.warn("archive a torrent before the cleanup", err, "torrent", rec.Name)
		if rec.Metadata == store.MetaNone && !sn.NoMetadata {
			s.exportOne(ctx, sv.c, sv.arch, rec, sn)
		}
		rec, _ = s.Torrent(ctx, rec.ID)
	}
	switch {
	case rec.Magnet == "":
		return rec, "no magnet link is stored: it could not be added again"
	case !filesKnown(rec):
		return rec, "its files are not known yet"
	}
	return rec, ""
}

// liveDownload is the latest of a grabbed torrent's downloads the queue can
// still remove; 0 for a torrent lootarr did not grab or whose downloads are
// all removed (it then leaves as one lootarr did not grab).
func liveDownload(rec store.TorrentRecord, ds []store.StoredDownload) int64 {
	for i := len(ds) - 1; i >= 0 && rec.DownloadID != 0; i-- {
		if ds[i].State != domain.StateRemoved {
			return ds[i].ID
		}
	}
	return 0
}

// outcomeOf reads what the removal did: a torrent out of its client with
// its removal recorded is removed; one the queue refused stays.
func (s *Service) outcomeOf(ctx context.Context, o CleanupOutcome) CleanupOutcome {
	rec, err := s.Torrent(ctx, o.TorrentID)
	switch {
	case err != nil:
		o.Outcome, o.Why = OutcomeFailed, err.Error()
		return o
	case rec.InClient || rec.Removal == nil:
		return kept(o, "lootarr could not remove it now: it is held, its media kind is not active or its client was not reached")
	}
	o.FilesRemoved, o.FilesKept, o.Outcome = rec.Removal.FilesRemoved, rec.Removal.FilesKept, OutcomeRemoved
	if o.FilesKept > 0 {
		o.Outcome = OutcomeRemovedKeptFiles
	}
	return o
}
