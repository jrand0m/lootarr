// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"fmt"
	"slices"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

// Download hints: when this node imports a download it found through one of
// its indexers, it tells its peers which release that was, per imported
// unit and quality. Imports from a peer, from a source, of a hand-added
// payload or without a download say nothing useful and publish no hint.

// OnQueueEvent handles the download events the federation follows:
// import.completed publishes hints and finishes peer fallbacks,
// search.completed may lead to an offer of a peer's copy.
func (s *Service) OnQueueEvent(ctx context.Context, ev domain.Event) {
	if !s.running() {
		return
	}
	if d, ok := ev.Data.(domain.ImportEventData); ok && ev.Type == domain.EvImportCompleted {
		s.warnErr("publish hint", s.publishHints(ctx, d.Outcome))
		s.warnErr("peer fallback", s.finishFallback(ctx, d.Outcome))
		s.warnErr("backfill import", s.backfillImported(ctx, d.Outcome))
		s.backfillSoon()
	}
	if ev.Type == domain.EvSearchCompleted {
		s.offerAfterSearch(ev)
	}
}

// warnErr logs a failure of what, with attrs before the error; nil logs nothing.
func (s *Service) warnErr(what string, err error, attrs ...any) {
	if err != nil {
		s.d.Log.Warn("federation: "+what, append(attrs, "err", err)...)
	}
}

// hintSource is where an import came from.
type hintSource struct {
	grab    domain.Grab
	indexer IndexerIdentity
}

// sourceOf reads the grab behind an import; ok is false when the import
// gives no hint.
func (s *Service) sourceOf(ctx context.Context, out domain.ImportOutcome) (hintSource, bool, error) {
	if !s.hintable(out) {
		return hintSource{}, false, nil
	}
	dl, err := s.d.Queue.Get(ctx, out.DownloadID)
	if err != nil || dl.Protocol == domain.ProtoPeer || dl.Protocol == domain.ProtoSource {
		return hintSource{}, false, err
	}
	g, _, err := s.d.Queue.Grab(ctx, dl.GrabID) // none found names no indexer
	if err != nil || len(g.Release.Indexers) == 0 {
		return hintSource{}, false, err
	}
	ix, ok := s.identity(g.Release.Indexers[0].Key)
	return hintSource{grab: g, indexer: ix}, ok, nil
}

// hintable reports whether an import came from a download this node can
// read the grab of.
func (s *Service) hintable(out domain.ImportOutcome) bool {
	return out.Status == domain.ImportImported && out.DownloadID != 0 && s.d.Queue != nil && s.d.Indexers != nil
}

func (s *Service) identity(key domain.ObjectKey) (IndexerIdentity, bool) {
	for _, id := range s.d.Indexers.Identities() {
		if id.Key == key {
			return id, true
		}
	}
	return IndexerIdentity{}, false
}

// hintOf is the hint of a grab: its quality as the rung's id, the guid
// only as its hash, a magnet only for a declared-public torrent, built
// from the info hash and the definition's trackers. The release's
// download link is never read. ok is false when the decision's quality
// is no known rung.
func hintOf(src hintSource) (crdt.Hint, bool) {
	q, ok := decide.QualityIDByName(src.grab.Decision.Quality)
	if !ok {
		return crdt.Hint{}, false
	}
	rel := src.grab.Release
	h := crdt.Hint{Title: rel.Title, Protocol: rel.Protocol, Size: rel.Size, Quality: string(q),
		IndexerDef: src.indexer.Def, Public: src.indexer.Public && rel.Protocol == domain.ProtoTorrent}
	h.InfoHash, _ = crdt.NormalInfoHash(rel.InfoHash)
	if rel.GUID != "" {
		h.GUIDHash = crdt.HashGUID(rel.GUID)
	}
	if h.Public && h.InfoHash != "" {
		h.Magnet, _ = crdt.BuildMagnet(h.InfoHash, h.Title, src.indexer.Trackers)
	}
	return h, true
}

// publishHints writes the hint of an import for each imported unit of a
// replicated item.
func (s *Service) publishHints(ctx context.Context, out domain.ImportOutcome) error {
	src, ok, err := s.sourceOf(ctx, out)
	if err != nil || !ok || !s.captures(src.grab.Kind) {
		return err
	}
	h, ok := hintOf(src)
	if !ok {
		return nil
	}
	units, err := s.unitsOf(ctx, src.grab.Kind, out.Imported())
	if err != nil {
		return err
	}
	for _, u := range units {
		if err := s.do(ctx, CmdPublishHint, func(ctx context.Context) error { return s.putHint(ctx, u, h) }); err != nil {
			return err
		}
	}
	return nil
}

// putHint stores a hint as a change of this node when the item is
// replicated and present (worker).
func (s *Service) putHint(ctx context.Context, u libUnit, h crdt.Hint) error {
	obs, ok, err := s.d.Store.ObservedByLocal(ctx, string(u.kind), u.owner)
	if err != nil || !ok {
		return err
	}
	key, err := crdt.ParseItemKey(obs.ItemKey)
	if err != nil {
		return err
	}
	if doc, err := loadItem(ctx, s.d.Store, key); err != nil || !doc.Present() {
		return err
	}
	d, err := s.writer.PutHint(key, u.unit, h, s.trackers)
	if err != nil {
		return err
	}
	if _, err := s.mergeDeltas(ctx, []crdt.Delta{d}); err != nil {
		return err
	}
	s.schedulePush()
	return nil
}

// trackers are the public trackers a magnet of a definition may name.
func (s *Service) trackers(def string) []string {
	if s.d.Indexers == nil {
		return nil
	}
	return s.d.Indexers.Trackers(def)
}

// libUnit is a unit of a library item: the owner (movie, series, artist)
// and the unit's name inside it.
type libUnit struct {
	kind  domain.MediaKind
	owner int64
	unit  string
}

// unitsOf names the units imported items make up: a movie; an episode, or
// a season pack when several episodes of one season came together; an
// album.
func (s *Service) unitsOf(ctx context.Context, kind domain.MediaKind, refs []domain.ItemRef) ([]libUnit, error) {
	switch kind {
	case domain.KindMovie:
		return movieUnits(refs), nil
	case domain.KindTV:
		return s.episodeUnits(ctx, refs)
	case domain.KindMusic:
		return s.albumUnits(ctx, refs)
	}
	return nil, nil
}

func movieUnits(refs []domain.ItemRef) []libUnit {
	out := make([]libUnit, 0, len(refs))
	for _, r := range refs {
		out = append(out, libUnit{kind: domain.KindMovie, owner: r.ID})
	}
	return out
}

func (s *Service) episodeUnits(ctx context.Context, refs []domain.ItemRef) ([]libUnit, error) {
	bySeason := map[libUnit][]domain.Episode{}
	var order []libUnit
	for _, r := range refs {
		e, err := s.d.TV.Episode(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		season := libUnit{kind: domain.KindTV, owner: e.SeriesID, unit: fmt.Sprintf("S%02d", e.Season)}
		if _, ok := bySeason[season]; !ok {
			order = append(order, season)
		}
		bySeason[season] = append(bySeason[season], e)
	}
	out := make([]libUnit, 0, len(order))
	for _, season := range order {
		if eps := bySeason[season]; len(eps) == 1 {
			season.unit = eps[0].Code()
		}
		out = append(out, season)
	}
	return out, nil
}

func (s *Service) albumUnits(ctx context.Context, refs []domain.ItemRef) ([]libUnit, error) {
	var out []libUnit
	for _, r := range refs {
		al, err := s.d.Music.Album(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		u := libUnit{kind: domain.KindMusic, owner: al.ArtistID, unit: al.MBID}
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out, nil
}
