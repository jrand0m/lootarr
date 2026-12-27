// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"cmp"
	"context"
	"path/filepath"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// Repeat downloads: a finished torrent the regular rules leave, whose every
// item the library already holds at the same or a better quality, leaves
// its client with every file the library and the other listed torrents do
// not use. The rules are lifecycle.RedundantCandidate and RedundantVerdict;
// the library's answer comes from the Shelf.

// mediaKinds are the kinds whose categories hold repeat downloads.
var mediaKinds = []domain.MediaKind{domain.KindMovie, domain.KindTV, domain.KindMusic}

// kindCategories maps the client categories lootarr files each media kind
// under to the kind.
func kindCategories(c queue.Downloader) map[string]domain.MediaKind {
	out := map[string]domain.MediaKind{}
	for _, k := range mediaKinds {
		out[queue.CategoryFor(c.Impl, k)] = k
	}
	return out
}

// seedRules turns the configured rules into the lifecycle's.
func seedRules(rules []config.SeedRule) []lifecycle.SeedRule {
	out := make([]lifecycle.SeedRule, len(rules))
	for i, r := range rules {
		out[i] = lifecycle.SeedRule(r)
	}
	return out
}

// repeat is the verdict on one candidate.
type repeat struct {
	decision lifecycle.Decision
	coverage lifecycle.Coverage
	disposal lifecycle.Disposal
}

// refreshShelf lets the shelf read the library once for this sync.
func (s *Service) refreshShelf(ctx context.Context) {
	if r, ok := s.d.Shelf.(Refresher); ok {
		s.warn("read the library for repeat downloads", r.Refresh(ctx))
	}
}

// repeatOne removes a torrent the regular rules left when it is a repeat
// download whose seeding is done.
func (s *Service) repeatOne(ctx context.Context, run clientRun, rec store.TorrentRecord, t lifecycle.Torrent,
	ds []store.StoredDownload) error {
	v, ok := s.judgeRepeat(ctx, run, rec, t, ds)
	if !ok || v.decision.Action != lifecycle.ActRemoveRedundant {
		return nil
	}
	return s.remove(ctx, rec, newPlan(v.decision, v.disposal, latest(ds), ByAutomation, s.d.Now()), ids(ds))
}

// judgeRepeat decides a torrent as a repeat download; false when it is no
// candidate (the reason is the rules', not the library's).
func (s *Service) judgeRepeat(ctx context.Context, run clientRun, rec store.TorrentRecord, t lifecycle.Torrent,
	ds []store.StoredDownload) (repeat, bool) {
	if s.waits(rec.SavePath) != nil || s.d.Shelf == nil || rec.Plan != nil || len(rec.Files) == 0 {
		return repeat{}, false
	}
	d, kind := lifecycle.RedundantCandidate(t, run.settings)
	if d.Action != lifecycle.ActCheck {
		return repeat{}, false
	}
	cov := s.d.Shelf.Cover(ctx, kind, s.titleOf(ctx, rec, ds), rec.Files, linkedItems(ds))
	files := s.identify(ctx, run.p, rec, ids(ds), checkStat)
	disp := lifecycle.Dispose(files, true, s.d.Roots(), rec.SavePath)
	disp = lifecycle.Spare(disp, func(rel string) bool { return run.inUse[filepath.Join(rec.SavePath, rel)] > 1 })
	return repeat{decision: lifecycle.RedundantVerdict(t, cov, run.settings), coverage: cov, disposal: disp}, true
}

// titleOf is the release name the quality is read from: the grab's title,
// else the download's, else the torrent's own name.
func (s *Service) titleOf(ctx context.Context, rec store.TorrentRecord, ds []store.StoredDownload) string {
	if len(ds) == 0 {
		return rec.Name
	}
	d := ds[len(ds)-1]
	g, ok, err := s.d.Downloads.Grab(ctx, d.GrabID)
	s.warn("read the grab of a download", err, "download", d.ID)
	if ok {
		return cmp.Or(g.Release.Title, d.Title, rec.Name)
	}
	return cmp.Or(d.Title, rec.Name)
}

// latest is the newest download of a torrent; 0 for one lootarr did not grab.
func latest(ds []store.StoredDownload) int64 {
	if len(ds) == 0 {
		return 0
	}
	return ds[len(ds)-1].ID
}

// linkedItems are every item the downloads of a torrent are linked to,
// each once; none for a torrent lootarr did not grab.
func linkedItems(ds []store.StoredDownload) []domain.ItemRef {
	var out []domain.ItemRef
	seen := map[domain.ItemRef]bool{}
	for _, d := range ds {
		for _, ref := range d.LinkedItems() {
			if !seen[ref] {
				seen[ref] = true
				out = append(out, ref)
			}
		}
	}
	return out
}

// RepeatEntry is one candidate of the repeat report.
type RepeatEntry struct {
	TorrentID int64                 `json:"torrentId"`
	Client    string                `json:"client"`
	Name      string                `json:"name"`
	Category  string                `json:"category"`
	Size      int64                 `json:"size"`
	Grabbed   bool                  `json:"grabbed"`
	Phase     lifecycle.Phase       `json:"phase"`
	Group     lifecycle.RepeatGroup `json:"group"`
	Reason    string                `json:"reason"`
	Items     []string              `json:"items"`
	Delete    int                   `json:"filesDeleted"` // files that would go with the torrent
	Keep      int                   `json:"filesKept"`
}

// RepeatTotal counts one group of the report.
type RepeatTotal struct {
	Count int   `json:"count"`
	Size  int64 `json:"size"`
}

// RepeatClient says whether a client removes repeats on its own.
type RepeatClient struct {
	Client    string `json:"client"`
	Automatic bool   `json:"automatic"`
}

// RepeatReport is what the repeat removal would do now; nothing changes.
type RepeatReport struct {
	Clients  []RepeatClient                        `json:"clients"`
	Torrents []RepeatEntry                         `json:"torrents"`
	Totals   map[lifecycle.RepeatGroup]RepeatTotal `json:"totals"`
}

// Repeats reports, for one client or all ("" ), the torrents the repeat
// removal looks at and what it would do with each, as if it were switched
// on; Automatic says whether it is.
func (s *Service) Repeats(ctx context.Context, client string) (RepeatReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rep := RepeatReport{Clients: []RepeatClient{}, Torrents: []RepeatEntry{}, Totals: map[lifecycle.RepeatGroup]RepeatTotal{}}
	idx, err := s.index(ctx)
	if err != nil {
		return rep, err
	}
	s.refreshShelf(ctx)
	cfg := s.d.Config()
	for _, c := range s.d.Clients() {
		if (client == "" || string(c.Key) == client) && archives(c) {
			err = s.reportClient(ctx, &rep, reached{c: c, settings: s.settings(ctx, c, cfg)}, idx)
			if err != nil {
				return rep, err
			}
		}
	}
	return rep, nil
}

// reportClient adds one client's candidates to the report.
func (s *Service) reportClient(ctx context.Context, rep *RepeatReport, r reached, idx downloadIndex) error {
	rep.Clients = append(rep.Clients, RepeatClient{Client: string(r.c.Key), Automatic: r.settings.AutoRemove && r.settings.RemoveRedundant})
	r.settings.AutoRemove, r.settings.RemoveRedundant = true, true
	recs, run, err := s.newClientRun(ctx, &pass{}, r)
	for _, rec := range recs {
		ds := idx.of(rec.Client, rec.InfoHash)
		if !rec.InClient {
			continue
		}
		if v, ok := s.judgeRepeat(ctx, run, rec, s.torrentOf(rec, ds), ds); ok {
			rep.add(rec, v)
		}
	}
	return err
}

func (rep *RepeatReport) add(rec store.TorrentRecord, v repeat) {
	g := lifecycle.RepeatGroupOf(v.decision, v.coverage)
	items := v.coverage.Items
	if items == nil {
		items = []string{}
	}
	rep.Torrents = append(rep.Torrents, RepeatEntry{TorrentID: rec.ID, Client: rec.Client, Name: rec.Name, Category: rec.Category,
		Size: rec.Size, Grabbed: rec.DownloadID != 0, Phase: rec.Phase, Group: g, Reason: v.decision.Reason, Items: items,
		Delete: len(v.disposal.Delete), Keep: len(v.disposal.Kept)})
	t := rep.Totals[g]
	t.Count++
	t.Size += rec.Size
	rep.Totals[g] = t
}
