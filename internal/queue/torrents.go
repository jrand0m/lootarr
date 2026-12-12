// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"sort"
	"time"

	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// ClientTorrent is one download as its client lists it, whatever its
// category or whether lootarr sent it. Kind, Download and Handle are set for
// the downloads lootarr manages; Stale marks lootarr's last known state of a
// client that could not be reached. Display and Picture are set by Describe.
type ClientTorrent struct {
	Client         domain.ObjectKey `json:"client"`
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Category       string           `json:"category,omitempty"`
	State          string           `json:"state"` // a queue state, or "seeding" for a completed download uploading now
	Progress       float64          `json:"progress"`
	Size           int64            `json:"size,omitempty"`
	Speed          int64            `json:"speed"`
	UpSpeed        int64            `json:"upSpeed,omitempty"`
	ETASeconds     int64            `json:"eta,omitempty"`
	LastActivityAt *time.Time       `json:"lastActivityAt,omitempty"`
	Kind           domain.MediaKind `json:"kind,omitempty"`
	Stale          bool             `json:"stale,omitempty"`
	Download       int64            `json:"downloadId,omitempty"`
	Handle         string           `json:"handle,omitempty"`
	Paused         bool             `json:"paused,omitempty"`
	Display        *display.Display `json:"display,omitempty"`
	Picture        string           `json:"picture,omitempty"`
}

// StateSeeding is the client view of a completed download that is uploading.
const StateSeeding = "seeding"

// TorrentList is every client's downloads, active first, then the most
// recently active, with the clients that could not be reached.
type TorrentList struct {
	Torrents    []ClientTorrent    `json:"torrents"`
	Unreachable []domain.ObjectKey `json:"unreachable,omitempty"`
}

// ClientTorrents lists what every download client holds, in all its
// categories. It only reads. A client that cannot be listed is named in
// Unreachable and shows lootarr's last known state of its downloads.
func (s *Service) ClientTorrents(ctx context.Context) (TorrentList, error) {
	known, err := s.d.Repo.Downloads(ctx, liveStates...)
	if err != nil {
		return TorrentList{}, err
	}
	mine := map[clientDownload]store.StoredDownload{}
	for _, d := range known {
		mine[clientDownload{d.Downloader, lower(d.DownloadID)}] = d
	}
	out := TorrentList{Torrents: []ClientTorrent{}}
	for _, c := range s.clients() {
		snaps, err := c.Impl.List(ctx, nil)
		if err != nil {
			out.Unreachable = append(out.Unreachable, c.Key)
			out.Torrents = append(out.Torrents, lastKnown(c.Key, known)...)
			continue
		}
		for _, sn := range snaps {
			out.Torrents = append(out.Torrents, fromSnapshot(c.Key, sn, mine[clientDownload{c.Key, lower(sn.DownloadID)}]))
		}
	}
	SortTorrents(out.Torrents)
	return out, nil
}

// liveStates are every download state but removed.
var liveStates = []domain.DownloadState{domain.StateQueued, domain.StateDownloading, domain.StateStalled, domain.StateCompleted,
	domain.StateImportPending, domain.StateImporting, domain.StateImportBlocked, domain.StateImported, domain.StateFailed}

// clientDownload names a download in a client; ids are compared without
// case, as the poll does (clients and indexers write hashes differently).
type clientDownload struct {
	client domain.ObjectKey
	id     string
}

// fromSnapshot is a client's view of a download; d is lootarr's download
// of it, zero when lootarr did not send it.
func fromSnapshot(client domain.ObjectKey, sn plugin.Snapshot, d store.StoredDownload) ClientTorrent {
	return ClientTorrent{Client: client, ID: sn.DownloadID, Name: sn.Name, Category: sn.Category, State: torrentState(sn),
		Progress: sn.Progress, Size: sn.Size, Speed: sn.Speed, UpSpeed: sn.UpSpeed, ETASeconds: sn.ETASeconds,
		LastActivityAt: sn.LastActivityAt, Kind: d.Kind, Download: d.ID, Handle: d.Handle, Paused: sn.Paused}
}

// lastKnown is lootarr's stored state of a client's downloads that are
// still in the client (not imported or removed).
func lastKnown(client domain.ObjectKey, known []store.StoredDownload) []ClientTorrent {
	var out []ClientTorrent
	for _, d := range known {
		if d.Downloader != client || d.State == domain.StateImported {
			continue
		}
		out = append(out, ClientTorrent{Client: client, ID: d.DownloadID, Name: d.Title, Category: d.Category, State: string(d.State),
			Progress: d.Progress, Size: d.Size, Speed: d.Speed, UpSpeed: d.UpSpeed, ETASeconds: d.ETASeconds,
			LastActivityAt: d.LastActivityAt, Kind: d.Kind, Stale: true, Download: d.ID, Handle: d.Handle})
	}
	return out
}

// torrentState is the client view of a snapshot's state: a completed
// download that is uploading is seeding.
func torrentState(sn plugin.Snapshot) string {
	if sn.State == domain.StateCompleted && sn.UpSpeed > 0 {
		return StateSeeding
	}
	return string(sn.State)
}

// rank orders downloads by activity: downloading, then other transfers
// (seeding), then idle.
func rank(t ClientTorrent) int {
	switch {
	case t.State == string(domain.StateDownloading) || t.Speed > 0:
		return 0
	case t.UpSpeed > 0:
		return 1
	}
	return 2
}

// SortTorrents orders downloads active first (downloading before seeding),
// then by last activity (newest
// first, unknown last), then by name (pure).
func SortTorrents(list []ClientTorrent) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		if at, bt := activity(a), activity(b); !at.Equal(bt) {
			return at.After(bt)
		}
		return a.Name < b.Name
	})
}

func activity(t ClientTorrent) time.Time {
	if t.LastActivityAt == nil {
		return time.Time{}
	}
	return *t.LastActivityAt
}
