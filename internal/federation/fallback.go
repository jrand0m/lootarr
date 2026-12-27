// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

// Peer fallback for stalled downloads: when a download shows no life (the
// stall verdict) and a peer holds its unit with files this node's profile
// accepts, the unit is fetched from that peer instead (automatic) or
// offered (manual). Only after the peer's copy is imported does the rule
// RulePeerFallback remove the dead download, its files and its release
// (blocklisted, no new search), after checking again that it is still dead
// and covers nothing else.

// RulePeerFallback is the rule that removes a download a peer's copy replaced.
const RulePeerFallback = "peerfallback"

// causePeerFallback is the removal cause; automation does not search again.
const causePeerFallback = "peer_fallback"

var _ automation.StallFallback = (*Service)(nil)

// AfterPoll looks at the queue's active downloads after each poll: the
// peer staging folder must not lie inside a folder another client saves
// to, and a dead download may be taken over by a peer.
func (s *Service) AfterPoll(ctx context.Context, active []store.StoredDownload) {
	if _, ok := s.Downloader(); !ok {
		return
	}
	s.warnErr("peer staging", s.peerDownloader().CheckSavePaths(savePaths(active)))
	now := s.clock.Now()
	for _, d := range active {
		if v, dead := s.stalled(d, now); dead && d.Protocol != domain.ProtoPeer {
			s.TakeOver(ctx, d, v)
		}
	}
}

// stalled is the stall verdict on a download whose storage is there; the
// time without it does not count.
func (s *Service) stalled(d store.StoredDownload, now time.Time) (automation.StallFinding, bool) {
	if s.d.Storage.Check(d.Kind, d.SavePath) != nil {
		return automation.StallFinding{}, false
	}
	return automation.StallVerdict(d, now, automation.StallLimits{From: s.d.ReturnedAt.Of(d.Kind, d.SavePath)})
}

// savePaths are the folders other download clients save to.
func savePaths(active []store.StoredDownload) []string {
	var out []string
	for _, d := range active {
		if d.Protocol != domain.ProtoPeer && d.SavePath != "" {
			out = append(out, d.SavePath)
		}
	}
	return out
}

// TakeOver offers a dead download to the peers: it reports true when a
// peer transfer now replaces it.
func (s *Service) TakeOver(ctx context.Context, d store.StoredDownload, _ automation.StallFinding) bool {
	w, ok, err := s.wantedUnit(ctx, d.Kind, d.LinkedItems())
	if err != nil || !ok || s.replacing(ctx, d.ID) {
		s.warnErr("peer fallback", err)
		return false
	}
	return s.fetchOrOffer(ctx, w, d.ID, func(p config.PeerFallback) string { return p.Stalled }, offerStalled)
}

// wantedUnit is the one replicated unit some library items make up.
type wantedUnit struct {
	key    crdt.ItemKey
	unit   string
	target Target
}

func (s *Service) wantedUnit(ctx context.Context, kind domain.MediaKind, refs []domain.ItemRef) (wantedUnit, bool, error) {
	units, err := s.unitsOf(ctx, kind, refs)
	if err != nil || len(units) != 1 {
		return wantedUnit{}, false, err
	}
	u := units[0]
	obs, ok, err := s.d.Store.ObservedByLocal(ctx, string(kind), u.owner)
	if err != nil || !ok {
		return wantedUnit{}, false, err
	}
	key, err := crdt.ParseItemKey(obs.ItemKey)
	if err != nil {
		return wantedUnit{}, false, err
	}
	t, ok := s.targetOf(ctx, libraryRef(kind, u.owner), u.unit)
	return wantedUnit{key: key, unit: u.unit, target: t}, ok, nil
}

// Replacing reports whether a peer transfer already stands in for download
// (or the transfers cannot be read).
func (s *Service) Replacing(ctx context.Context, download int64) bool {
	return s.replacing(ctx, download)
}

// replacing reports whether a peer transfer already stands in for download.
func (s *Service) replacing(ctx context.Context, download int64) bool {
	jobs, err := s.d.Store.TransfersIn(ctx, string(peerdl.StateQueued), string(peerdl.StateDownloading),
		string(peerdl.StateStalled), string(peerdl.StateCompleted))
	return err != nil || slices.ContainsFunc(jobs, func(t store.FedTransfer) bool { return t.Replaces == download })
}

// Offer reasons.
const (
	offerStalled  = "stalled"
	offerNotFound = "not-found"
)

// fetchOrOffer asks the candidate peers in turn; the first that holds the
// unit with files the profile accepts gets the transfer (automatic) or an
// offer (manual). It reports whether a transfer started.
func (s *Service) fetchOrOffer(ctx context.Context, w wantedUnit, replaces int64, policy func(config.PeerFallback) string, reason string) bool {
	cfg := s.d.Config().Peers
	for _, peer := range s.candidates(ctx, w) {
		mode := policy(cfg[peer].Fallback)
		if mode != policyAutomatic && mode != policyManual {
			continue
		}
		hr, ok := s.holds(ctx, peer, w, replaces)
		switch {
		case !ok:
			continue
		case mode == policyAutomatic:
			return s.fetch(ctx, w, hr)
		default:
			s.warnErr("record offer", s.offer(ctx, w, peer, reason, hr))
			return false
		}
	}
	return false
}

// candidates are the peers sharing the item's kind: the origins of its
// hints for the unit first, newest first, then the others by id.
func (s *Service) candidates(ctx context.Context, w wantedUnit) []string {
	var hinted, rest []string
	if doc, err := loadItem(ctx, s.d.Store, w.key); err == nil {
		for _, rh := range s.hintsOf(doc) {
			if rh.unit == w.unit && !slices.Contains(hinted, rh.at.Node) && s.shares(rh.at.Node, w.key.Kind()) {
				hinted = append(hinted, rh.at.Node)
			}
		}
	}
	for id := range s.d.Config().Peers {
		if !slices.Contains(hinted, id) && s.shares(id, w.key.Kind()) {
			rest = append(rest, id)
		}
	}
	slices.Sort(rest)
	return append(hinted, rest...)
}

func (s *Service) shares(peer string, kind domain.MediaKind) bool {
	p, ok := s.d.Config().Peers[peer]
	return ok && slices.Contains(p.Kinds, kind)
}

// holds reads the peer's manifest of the unit and decides on the release it
// describes; ok when the peer has files this node's profile accepts.
func (s *Service) holds(ctx context.Context, peer string, w wantedUnit, replaces int64) (HintedRelease, bool) {
	hr, err := s.peerRelease(ctx, peer, w, replaces)
	return hr, err == nil
}

// errRefused says this node's profile does not take the peer's copy.
var errRefused = errors.New("the profile refuses the peer's copy")

// peerRelease is the peer's copy of the unit when this node's profile
// accepts it; peerdl.ErrPreparing while the peer still reads its files.
func (s *Service) peerRelease(ctx context.Context, peer string, w wantedUnit, replaces int64) (HintedRelease, error) {
	src, err := s.peerSource(peer)
	if err != nil {
		return HintedRelease{}, err
	}
	man, err := src.Open(w.key.String(), w.unit).Manifest(ctx)
	if err == nil && len(man.Files) == 0 {
		err = peerdl.ErrNotFound
	}
	if err != nil {
		return HintedRelease{}, err
	}
	hr := HintedRelease{Release: domain.Release{Title: man.Release, Protocol: domain.ProtoPeer, Size: man.Size()},
		Payload:  &plugin.Payload{Kind: peerdl.PayloadKind, URL: peerdl.PeerURL(peer, w.key.String(), w.unit, replaces), Name: man.Release},
		Replaces: replaces, Downloader: PeerDownloader}
	d, err := s.d.Search.DecideHinted(ctx, w.target, hr)
	if err == nil && !d.Accepted {
		err = errRefused
	}
	return hr, err
}

// fetch grabs the peer's copy through the peer download client.
func (s *Service) fetch(ctx context.Context, w wantedUnit, hr HintedRelease) bool {
	d, err := s.d.Search.GrabHinted(ctx, w.target, hr)
	if err != nil || !d.Accepted {
		s.d.Log.Warn("federation: fetch from peer", "item", w.key.String(), "unit", w.unit, "err", err, "reasons", d.Reasons)
		return false
	}
	return true
}

// offer keeps a "get from peer" offer (worker).
func (s *Service) offer(ctx context.Context, w wantedUnit, peer, reason string, hr HintedRelease) error {
	o := store.FedOffer{ItemKey: w.key.String(), Unit: w.unit, Peer: peer, Reason: reason, Quality: hr.Release.Title,
		CreatedAt: s.clock.Now()}
	return s.do(ctx, CmdRecordOffer, func(ctx context.Context) error { return s.d.Store.PutOffer(ctx, o) })
}

// finishFallback removes the download a peer's copy replaced, once that copy
// is imported, through the peer fallback rule.
func (s *Service) finishFallback(ctx context.Context, out domain.ImportOutcome) error {
	if s.d.Rules == nil {
		return nil
	}
	t, _, err := s.importedTransfer(ctx, out) // none found replaces nothing
	if err != nil || t.Replaces == 0 {
		return err
	}
	dl, err := s.d.Queue.Get(ctx, out.DownloadID)
	if err != nil {
		return err
	}
	c := rules.Candidate{Key: strconv.FormatInt(t.Replaces, 10), Ops: []string{"remove download", "delete its files", "blocklist"},
		Evidence: map[string]any{"download": t.Replaces, "replacedBy": dl.ID, "peer": t.Peer, "item": t.ItemKey, "unit": t.Unit,
			"items": refStrings(dl.LinkedItems())}}
	_, err = s.d.Rules.Apply(ctx, RulePeerFallback, c)
	return err
}

func refStrings(refs []domain.ItemRef) []string {
	out := make([]string, len(refs))
	for i, r := range refs {
		out[i] = r.String()
	}
	return out
}

// PeerFallbackRule is the rule that removes a dead download after a peer's
// copy replaced it; current is the running federation (nil while off).
func PeerFallbackRule(current func() *Service) rules.Rule {
	return rules.Rule{ID: RulePeerFallback, Mode: rules.ModeLive, Subject: "download", Trigger: "when a copy from a peer is imported",
		Description: "Removes a dead download once a copy fetched from a peer is imported",
		Recheck: func(ctx context.Context, c rules.Candidate) (bool, error) {
			s := current()
			if s == nil {
				return false, nil
			}
			return s.stillReplaceable(ctx, c)
		},
		Act: func(ctx context.Context, c rules.Candidate) (string, error) {
			s := current()
			if s == nil {
				return "", ErrStopped
			}
			id, _ := strconv.ParseInt(c.Key, 10, 64)
			return "", s.d.Queue.Remove(ctx, id, causePeerFallback, true, true)
		},
	}
}

var errCoversOthers = errors.New("covers other items")

// stillReplaceable checks, right before removal, that the download is
// still dead, has not completed, and covers no wanted item the peer's copy
// did not bring.
func (s *Service) stillReplaceable(ctx context.Context, c rules.Candidate) (bool, error) {
	id, err := strconv.ParseInt(c.Key, 10, 64)
	if err != nil {
		return false, err
	}
	d, err := s.d.Queue.Get(ctx, id)
	if err != nil {
		return false, err
	}
	_, dead := s.stalled(d, s.clock.Now())
	if !dead || d.CompletedAt != nil {
		return false, nil
	}
	if coversOthers(d, c.Evidence["items"]) {
		s.d.Log.Info("federation: dead download kept", "download", id, "reason", errCoversOthers)
		return false, nil
	}
	return true, nil
}

// coversOthers reports whether a download links items, not yet imported,
// that the replacing copy did not bring.
func coversOthers(d store.StoredDownload, brought any) bool {
	got, _ := brought.([]string)
	return slices.ContainsFunc(d.Links, func(l domain.DownloadLink) bool {
		return l.Status != domain.LinkImported && !slices.Contains(got, l.Item.String())
	})
}
