// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/store"
)

// Re-download offers: when a library file goes missing, the keeper offers
// the archived torrent that brought it for download again; the owner
// accepts or dismisses, and a new download for the item closes the offer.

// States of an offer.
const (
	OfferOpen       = "open"
	OfferAccepted   = "accepted"
	OfferDismissed  = "dismissed"
	OfferSuperseded = "superseded"
)

// reasonMissing is the file check's reason for a library file gone from
// disk (file.deleted).
const reasonMissing = "missing"

// liveStates are the states of a download still on its way to the library.
var liveStates = []domain.DownloadState{domain.StateQueued, domain.StateDownloading, domain.StateStalled,
	domain.StateCompleted, domain.StateImportPending, domain.StateImporting, domain.StateImportBlocked}

// OfferView is an offer with the name of its torrent.
type OfferView struct {
	ID        int64          `json:"id"`
	TorrentID int64          `json:"torrentId"`
	Name      string         `json:"name"`
	Item      domain.ItemRef `json:"item"`
	Path      string         `json:"path"`
	State     string         `json:"state"`
	OfferedAt time.Time      `json:"offeredAt"`
}

// onFileDeleted offers the torrent of a library file gone missing to each
// item that lost it.
func (s *Service) onFileDeleted(ctx context.Context, ev domain.Event) {
	data, ok := ev.Data.(domain.FileEventData)
	if !ok || data.Reason != reasonMissing {
		return
	}
	sources := s.offerSources(ctx, data.Path)
	live, err := s.d.Downloads.Downloads(ctx, liveStates...)
	s.warn("read the live downloads", err)
	for _, it := range ev.Items {
		if id, ok := lifecycle.ChooseOffer(sources, linked(live, it.Ref)); ok {
			s.offer(ctx, id, it.Ref, data.Path)
		}
	}
}

// offerSources are the downloads whose imports brought a library file to
// path, with their torrent records. A download lootarr removed after its
// import counts as imported: its file came from it.
func (s *Service) offerSources(ctx context.Context, path string) []lifecycle.OfferSource {
	imports, err := s.d.Library.ImportsOfDest(ctx, path)
	s.warn("read the imports of a missing file", err, "path", path)
	var out []lifecycle.OfferSource
	for _, imp := range imports {
		d, ok, err := s.d.Downloads.Download(ctx, imp.DownloadID)
		if err != nil || !ok {
			continue
		}
		src := lifecycle.OfferSource{DownloadID: d.ID, State: d.State, GrabbedAt: d.AddedAt}
		if d.State == domain.StateRemoved {
			src.State = domain.StateImported
		}
		if rec, ok, _ := s.d.Torrents.ByDownload(ctx, d.ID); ok {
			src.TorrentID, src.HasMagnet = rec.ID, rec.Magnet != ""
		}
		out = append(out, src)
	}
	return out
}

// linked reports a download linked to the item.
func linked(ds []store.StoredDownload, item domain.ItemRef) bool {
	for _, d := range ds {
		for _, ref := range d.LinkedItems() {
			if ref == item {
				return true
			}
		}
	}
	return false
}

// offer opens one offer for a torrent and an item, and tells history,
// the stream and the log; an open one is left as it is.
func (s *Service) offer(ctx context.Context, torrentID int64, item domain.ItemRef, path string) {
	id, created, err := s.d.Torrents.PutOffer(ctx, store.TorrentOffer{TorrentID: torrentID, Item: item, Path: path,
		OfferedAt: s.d.Now().UTC()})
	if err != nil || !created {
		s.warn("offer a re-download", err, "path", path)
		return
	}
	rec, _ := s.Torrent(ctx, torrentID)
	_, err = s.d.Pub.Publish(domain.Event{Type: domain.EvRedownloadOffered, Actor: "system", Kind: item.Kind,
		Items: []domain.EventItem{{Ref: item}}, Data: domain.RedownloadOfferData{Offer: id, TorrentID: torrentID,
			Name: rec.Name, Item: item, Path: path}})
	s.warn("publish a re-download offer", err)
	s.d.Log.Info("re-download offered", "torrent", rec.Name, "item", item.String(), "path", path,
		"why", "its library file went missing")
}

// Offers lists the offers in a state ("" or "all" = every state), newest
// first.
func (s *Service) Offers(ctx context.Context, state string) ([]OfferView, error) {
	if state == "all" {
		state = ""
	}
	offers, err := s.d.Torrents.Offers(ctx, state)
	out := make([]OfferView, 0, len(offers))
	names := map[int64]string{}
	for _, o := range offers {
		if _, ok := names[o.TorrentID]; !ok {
			rec, _ := s.Torrent(ctx, o.TorrentID)
			names[o.TorrentID] = rec.Name
		}
		out = append(out, viewOf(o, names[o.TorrentID]))
	}
	return out, err
}

func viewOf(o store.TorrentOffer, name string) OfferView {
	return OfferView{ID: o.ID, TorrentID: o.TorrentID, Name: name, Item: o.Item, Path: o.Path, State: o.State,
		OfferedAt: o.OfferedAt}
}

// AnswerOffer accepts an open offer (the torrent is downloaded again) or
// dismisses it. A failed re-download leaves the offer open.
func (s *Service) AnswerOffer(ctx context.Context, id int64, accept bool) (OfferView, *Readd, error) {
	o, ok, err := s.d.Torrents.Offer(ctx, id)
	switch {
	case err != nil || !ok:
		return OfferView{}, nil, orNotFound(ok, err)
	case o.State != OfferOpen:
		return OfferView{}, nil, ErrOfferClosed
	}
	var readd *Readd
	o.State = OfferDismissed
	if accept {
		r, err := s.Redownload(ctx, o.TorrentID)
		if err != nil {
			return OfferView{}, nil, err
		}
		readd, o.State = &r, OfferAccepted
	}
	if err := s.d.Torrents.CloseOffer(ctx, id, o.State, s.d.Now().UTC()); err != nil {
		return OfferView{}, nil, err
	}
	rec, _ := s.Torrent(ctx, o.TorrentID)
	s.d.Log.Info("re-download offer answered", "torrent", rec.Name, "item", o.Item.String(), "state", o.State)
	return viewOf(o, rec.Name), readd, nil
}

// supersede closes the open offers whose item got a new download since the
// offer (one still on its way, or one already imported).
func (s *Service) supersede(ctx context.Context, idx downloadIndex) {
	open, err := s.d.Torrents.Offers(ctx, OfferOpen)
	s.warn("read the open re-download offers", err)
	for _, o := range open {
		if !newerDownload(idx, o) {
			continue
		}
		err := s.d.Torrents.CloseOffer(ctx, o.ID, OfferSuperseded, s.d.Now().UTC())
		s.warn("close a superseded re-download offer", err)
		s.d.Log.Info("re-download offer superseded", "item", o.Item.String(), "path", o.Path,
			"why", "a new download for the item started")
	}
}

// newerDownload reports a download of the offer's item, grabbed after the
// offer, that did not fail or go.
func newerDownload(idx downloadIndex, o store.TorrentOffer) bool {
	for _, ds := range idx {
		for _, d := range ds {
			gone := d.State == domain.StateFailed || d.State == domain.StateRemoved
			if !gone && d.AddedAt.After(o.OfferedAt) && linked([]store.StoredDownload{d}, o.Item) {
				return true
			}
		}
	}
	return false
}
