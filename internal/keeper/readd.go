// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"fmt"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// Readd is a torrent added again: the grab and the download it started
// (both 0 for a torrent lootarr did not grab, which goes to its client
// directly).
type Readd struct {
	GrabID     int64 `json:"grabId"`
	DownloadID int64 `json:"downloadId"`
}

// Redownload adds an archived torrent to its client again: the stored
// .torrent bytes when there are any, else the magnet. A torrent lootarr
// grabbed goes through the queue as the original grab did (kind, items,
// release), picked by hand; one lootarr did not grab is added to its
// recorded category with no items, as it was, so it stays one lootarr
// did not grab.
func (s *Service) Redownload(ctx context.Context, torrentID int64) (Readd, error) {
	rec, err := s.Torrent(ctx, torrentID)
	if err != nil {
		return Readd{}, err
	}
	payload, err := s.payloadOf(ctx, rec)
	if err != nil {
		return Readd{}, err
	}
	c, err := s.holder(ctx, rec)
	if err != nil {
		return Readd{}, err
	}
	g, ok, err := s.grabOf(ctx, rec)
	if err != nil {
		return Readd{}, err
	}
	if !ok {
		return Readd{}, s.addAsBefore(ctx, c, rec, payload)
	}
	return s.regrab(ctx, rec, g, payload)
}

// grabOf is the grab of the download that grabbed a torrent; false for a
// torrent lootarr did not grab (or whose grab is gone).
func (s *Service) grabOf(ctx context.Context, rec store.TorrentRecord) (domain.Grab, bool, error) {
	d, ok, err := s.d.Downloads.Download(ctx, rec.DownloadID)
	if err != nil || !ok {
		return domain.Grab{}, false, err
	}
	return s.d.Downloads.Grab(ctx, d.GrabID)
}

// payloadOf is what adds the torrent again.
func (s *Service) payloadOf(ctx context.Context, rec store.TorrentRecord) (plugin.Payload, error) {
	b, ok, err := s.d.Torrents.Metadata(ctx, rec.ID)
	switch {
	case err != nil:
		return plugin.Payload{}, err
	case ok:
		return plugin.Payload{Kind: "torrent", Content: b, Name: rec.Name}, nil
	case rec.Magnet != "":
		return plugin.Payload{Kind: "magnet", URL: rec.Magnet, Name: rec.Name}, nil
	}
	return plugin.Payload{}, ErrNoMagnet
}

// holder is the torrent's client, when it is reachable and does not hold
// the torrent now.
func (s *Service) holder(ctx context.Context, rec store.TorrentRecord) (queue.Downloader, error) {
	c, ok := s.client(domain.ObjectKey(rec.Client))
	if !ok || !archives(c) {
		return c, ErrUnavailable
	}
	snaps, err := c.Impl.List(ctx, []string{rec.InfoHash})
	if err != nil {
		return c, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	for _, sn := range snaps {
		if strings.EqualFold(sn.DownloadID, rec.InfoHash) {
			return c, ErrConflict
		}
	}
	return c, nil
}

// regrab sends the torrent through the queue as its original grab.
func (s *Service) regrab(ctx context.Context, rec store.TorrentRecord, g domain.Grab, payload plugin.Payload) (Readd, error) {
	items := make([]domain.EventItem, len(g.ItemRefs))
	for i, ref := range g.ItemRefs {
		items[i] = domain.EventItem{Ref: ref}
	}
	ng, err := s.d.Queue.Grab(ctx, queue.GrabRequest{Kind: g.Kind, Items: items, Release: g.Release, Decision: g.Decision,
		Origin: domain.OriginInteractive, Downloader: domain.ObjectKey(rec.Client), Payload: &payload})
	if err != nil {
		return Readd{}, err
	}
	r := Readd{GrabID: ng.ID, DownloadID: s.downloadOfGrab(ctx, ng.ID)}
	s.d.Log.Info("torrent re-added", "torrent", rec.Name, "client", rec.Client, "payload", payload.Kind, "download", r.DownloadID)
	return r, nil
}

// downloadOfGrab is the live download a grab started; 0 when none.
func (s *Service) downloadOfGrab(ctx context.Context, grabID int64) int64 {
	ds, err := s.d.Downloads.Downloads(ctx, liveStates...)
	s.warn("find the download of a grab", err, "grab", grabID)
	for _, d := range ds {
		if d.GrabID == grabID {
			return d.ID
		}
	}
	return 0
}

// addAsBefore adds a torrent lootarr did not grab to its client, in its
// recorded category.
func (s *Service) addAsBefore(ctx context.Context, c queue.Downloader, rec store.TorrentRecord, payload plugin.Payload) error {
	if _, err := c.Impl.Add(ctx, plugin.AddRequest{Payload: payload, Category: rec.Category}); err != nil {
		return err
	}
	s.d.Log.Info("torrent re-added", "torrent", rec.Name, "client", rec.Client, "payload", payload.Kind, "category", rec.Category)
	return nil
}
