// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// Using a peer's hint: when a replicated item's first search is due, each
// hinted unit is tried (a) through a running indexer of the same definition,
// matching the release by info hash, then by the hash of its guid, (b) as a
// public magnet, and the item gets a normal search when no hint led to a
// grab or wanted units are left without one. Every try is recorded as a
// federation.hint event. The receiver's own profile decides on every hinted
// release.

// What became of a hint.
const (
	hintUsed      = "used"
	hintRejected  = "rejected"
	hintNoMatch   = "no-match"
	hintNoIndexer = "no-indexer"
)

var seasonUnit = regexp.MustCompile(`^S([0-9]{2,4})$`)

// checkedHints drops the hints of received changes that are not in their
// strict form; the changes themselves are kept.
func (s *Service) checkedHints(deltas []crdt.Delta) []crdt.Delta {
	out := slices.Clone(deltas)
	for i := range out {
		out[i].Item = s.checkedItem(out[i].Item)
	}
	return out
}

// checkedItem keeps only the hints of a received document that pass the
// same checks a sender must make.
func (s *Service) checkedItem(it crdt.Item) crdt.Item {
	if len(it.Hints) == 0 {
		return it
	}
	hints := maps.Clone(it.Hints)
	maps.DeleteFunc(hints, func(_ crdt.HintKey, r crdt.Register) bool {
		_, err := crdt.ParseHint(r.Value, s.trackers)
		return err != nil
	})
	it.Hints = hints
	return it
}

// hintsArrived makes queued items whose hint just arrived due now (worker).
func (s *Service) hintsArrived(ctx context.Context, deltas []crdt.Delta) error {
	moved := false
	for _, d := range deltas {
		if len(d.Item.Hints) == 0 || d.Dot.Stream.Origin == s.node.origin {
			continue
		}
		queued, err := s.d.Store.SearchQueued(ctx, d.Item.Key.String())
		if err != nil {
			return err
		}
		if queued {
			moved = true
			err = s.d.Store.QueueSearch(ctx, store.FedSearch{ItemKey: d.Item.Key.String(), Due: s.clock.Now(), Reason: reasonHintWait})
		}
		if err != nil {
			return err
		}
	}
	if moved {
		return s.armSearch(ctx)
	}
	return nil
}

// searchDue runs the first search of a released entry (background).
func (s *Service) searchDue(ctx context.Context, e dueSearch) {
	if e.reason != reasonHintRetry && s.useHints(ctx, e) {
		return
	}
	s.warnErr("search", s.d.Search.Search(ctx, e.ref), "item", e.ref.String())
}

// receivedHint is a usable hint of a document.
type receivedHint struct {
	unit string
	hint crdt.Hint
	at   crdt.HLC
}

// hintsOf lists a document's hints that pass the strict check, per unit
// newest first.
func (s *Service) hintsOf(doc crdt.Item) []receivedHint {
	var out []receivedHint
	for k, r := range doc.Hints {
		if h, err := crdt.ParseHint(r.Value, s.trackers); err == nil {
			out = append(out, receivedHint{unit: k.Unit, hint: h, at: r.Stamp})
		}
	}
	slices.SortFunc(out, func(a, b receivedHint) int {
		return cmp.Or(strings.Compare(a.unit, b.unit), b.at.Compare(a.at))
	})
	return out
}

// useHints tries the item's hints and reports whether they leave nothing
// for a normal search.
func (s *Service) useHints(ctx context.Context, e dueSearch) bool {
	doc, err := loadItem(ctx, s.d.Store, e.key)
	s.warnErr("hinted search", err) // a document that cannot be read has no hints
	grabbed := map[string]bool{}
	for _, rh := range s.hintsOf(doc) {
		if grabbed[rh.unit] {
			continue
		}
		if t, ok := s.targetOf(ctx, e.ref, rh.unit); ok && s.tryHint(ctx, e.key, t, rh) {
			grabbed[rh.unit] = true
		}
	}
	return len(grabbed) > 0 && s.covered(ctx, e.ref, grabbed)
}

// tryHint uses one hint and records what became of it.
func (s *Service) tryHint(ctx context.Context, key crdt.ItemKey, t Target, rh receivedHint) bool {
	res := s.hintResult(ctx, t, rh.hint)
	_, _ = s.d.Bus.Publish(domain.Event{Type: domain.EvFederationHint, Actor: "federation", Kind: key.Kind(),
		Items: []domain.EventItem{{Ref: t.Item, Title: key.String()}},
		Data:  domain.FederationHintData{ItemKey: key.String(), Outcome: res.outcome, Reason: res.reason, Peer: rh.at.Node}})
	return res.outcome == hintUsed
}

type hintResult struct{ outcome, reason string }

func (s *Service) hintResult(ctx context.Context, t Target, h crdt.Hint) hintResult {
	res := hintResult{outcome: hintNoIndexer}
	for _, ix := range s.indexersOf(h.IndexerDef) {
		rels, err := s.d.Search.SearchOne(ctx, t, ix.Key)
		if rel, ok := matchHint(rels, h); ok && err == nil {
			return s.grabHinted(ctx, t, HintedRelease{Release: rel})
		}
		res = hintResult{outcome: hintNoMatch, reason: errText(err)}
	}
	if h.Magnet != "" {
		return s.grabHinted(ctx, t, magnetRelease(h))
	}
	return res
}

func (s *Service) indexersOf(def string) []IndexerIdentity {
	if s.d.Indexers == nil {
		return nil
	}
	var out []IndexerIdentity
	for _, id := range s.d.Indexers.Identities() {
		if id.Def == def {
			out = append(out, id)
		}
	}
	return out
}

// matchHint finds the hinted release by its info hash, else by the hash of
// its guid.
func matchHint(rels []domain.Release, h crdt.Hint) (domain.Release, bool) {
	byHash := func(r domain.Release) bool { n, ok := crdt.NormalInfoHash(r.InfoHash); return ok && n == h.InfoHash }
	byGUID := func(r domain.Release) bool { return r.GUID != "" && crdt.HashGUID(r.GUID) == h.GUIDHash }
	for _, same := range []func(domain.Release) bool{byHash, byGUID} {
		if i := slices.IndexFunc(rels, same); i >= 0 {
			return rels[i], true
		}
	}
	return domain.Release{}, false
}

// magnetRelease is the release a public hint describes, with its magnet.
func magnetRelease(h crdt.Hint) HintedRelease {
	rel := domain.Release{Title: h.Title, Protocol: h.Protocol, Size: h.Size, InfoHash: h.InfoHash}
	return HintedRelease{Release: rel, Payload: &plugin.Payload{Kind: "magnet", URL: h.Magnet, Name: h.Title}}
}

func (s *Service) grabHinted(ctx context.Context, t Target, hr HintedRelease) hintResult {
	d, err := s.d.Search.GrabHinted(ctx, t, hr)
	switch {
	case err != nil:
		return hintResult{outcome: hintRejected, reason: err.Error()}
	case !d.Accepted:
		return hintResult{outcome: hintRejected, reason: strings.Join(d.Reasons, "; ")}
	}
	return hintResult{outcome: hintUsed}
}

// targetOf is the wanted unit of a library item (movie, series, artist) a
// hint names; false when this library has no such unit.
func (s *Service) targetOf(ctx context.Context, owner domain.ItemRef, unit string) (Target, bool) {
	switch owner.Kind {
	case domain.KindMovie:
		return Target{Item: owner}, unit == ""
	case domain.KindTV:
		return s.episodeTarget(ctx, owner, unit)
	case domain.KindMusic:
		return s.albumTarget(ctx, owner, unit)
	}
	return Target{}, false
}

func (s *Service) episodeTarget(ctx context.Context, series domain.ItemRef, unit string) (Target, bool) {
	if m := seasonUnit.FindStringSubmatch(unit); m != nil {
		n, _ := strconv.Atoi(m[1])
		return Target{Item: series, Season: n}, true
	}
	eps, err := s.d.TV.Episodes(ctx, series.ID)
	if i := slices.IndexFunc(eps, func(e domain.Episode) bool { return e.Code() == unit }); err == nil && i >= 0 {
		return Target{Item: eps[i].Ref()}, true
	}
	return Target{}, false
}

func (s *Service) albumTarget(ctx context.Context, artist domain.ItemRef, unit string) (Target, bool) {
	albums, err := s.d.Music.Albums(ctx, artist.ID)
	if i := slices.IndexFunc(albums, func(a domain.Album) bool { return a.MBID == unit }); err == nil && i >= 0 {
		return Target{Item: albums[i].Ref()}, true
	}
	return Target{}, false
}

// covered reports whether the grabbed units cover every unit of the item
// still wanted here (monitored, without files).
func (s *Service) covered(ctx context.Context, owner domain.ItemRef, grabbed map[string]bool) bool {
	switch owner.Kind {
	case domain.KindTV:
		return s.episodesCovered(ctx, owner.ID, grabbed)
	case domain.KindMusic:
		return s.albumsCovered(ctx, owner.ID, grabbed)
	}
	return true
}

func (s *Service) episodesCovered(ctx context.Context, seriesID int64, grabbed map[string]bool) bool {
	eps, err := s.d.TV.Episodes(ctx, seriesID)
	return err == nil && !slices.ContainsFunc(eps, func(e domain.Episode) bool {
		return e.Monitored && e.FileID == 0 && !grabbed[e.Code()] && !grabbed[fmt.Sprintf("S%02d", e.Season)]
	})
}

func (s *Service) albumsCovered(ctx context.Context, artistID int64, grabbed map[string]bool) bool {
	albums, err := s.d.Music.Albums(ctx, artistID)
	return err == nil && !slices.ContainsFunc(albums, func(a domain.Album) bool {
		return a.Monitored && !grabbed[a.MBID] && !s.hasFiles(ctx, a.Ref())
	})
}

func (s *Service) hasFiles(ctx context.Context, item domain.ItemRef) bool {
	if s.d.Library == nil {
		return false
	}
	files, err := s.d.Library.FilesOf(ctx, item)
	return err == nil && len(files) > 0
}
