// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/queue"
)

// ClientTorrentsOut is list_client_torrents: one page of what the download
// clients hold, with counts and speeds over all of it.
type ClientTorrentsOut struct {
	Items       []queue.ClientTorrent `json:"items"`
	NextCursor  string                `json:"nextCursor,omitempty"`
	Total       int                   `json:"total"`
	Counts      map[string]int        `json:"counts"`
	DownSpeed   int64                 `json:"downSpeed"`
	UpSpeed     int64                 `json:"upSpeed"`
	Unreachable []domain.ObjectKey    `json:"unreachable,omitempty"`
}

type clientTorrentsArgs struct {
	paging
	Downloader string `json:"downloader"`
}

func (s *Service) clientTorrentsTool() Tool {
	return Tool{Name: "list_client_torrents", Title: "Torrents in the download clients",
		Description: "Everything the download clients hold, in every category and whether or not lootarr sent it: name, state " +
			"(seeding for completed downloads uploading now), progress, speeds and ETA, active first, then the most recently active. " +
			"Downloads lootarr manages carry their media kind; a client that cannot be reached shows lootarr's last known state (stale).",
		Input: object(withPaging(map[string]schema{"downloader": str("Only this client (key from list_downloaders).")})),
		Run:   bind(s.listClientTorrents)}
}

func (s *Service) listClientTorrents(ctx context.Context, in clientTorrentsArgs) (Result, error) {
	if _, err := in.offset(); err != nil {
		return Result{}, err
	}
	list, err := s.d.Downloaders.ClientTorrents(ctx)
	if err != nil {
		return Result{}, err
	}
	all := filterTorrents(list, domain.ObjectKey(in.Downloader))
	p, err := slicePage(all.Torrents, in.paging)
	if err != nil {
		return Result{}, err
	}
	out := summarise(all)
	out.Items, out.NextCursor = p.Items, p.NextCursor
	text := countText(len(all.Torrents), "torrents in the download clients", out.NextCursor)
	return Result{Text: text, Data: out}, nil
}

// filterTorrents keeps one client's torrents ("" keeps all).
func filterTorrents(l queue.TorrentList, client domain.ObjectKey) queue.TorrentList {
	if client == "" {
		return l
	}
	out := queue.TorrentList{Torrents: []queue.ClientTorrent{}}
	for _, t := range l.Torrents {
		if t.Client == client {
			out.Torrents = append(out.Torrents, t)
		}
	}
	for _, k := range l.Unreachable {
		if k == client {
			out.Unreachable = append(out.Unreachable, k)
		}
	}
	return out
}

// summarise counts states and adds speeds over every torrent (pure).
func summarise(l queue.TorrentList) ClientTorrentsOut {
	out := ClientTorrentsOut{Total: len(l.Torrents), Counts: map[string]int{}, Unreachable: l.Unreachable}
	for _, t := range l.Torrents {
		out.Counts[t.State]++
		out.DownSpeed += t.Speed
		out.UpSpeed += t.UpSpeed
	}
	return out
}
