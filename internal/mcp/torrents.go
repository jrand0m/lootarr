// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/handle"
	"github.com/jrand0m/lootarr/internal/queue"
)

// maxDownloadIDs bounds the downloadIds filter.
const maxDownloadIDs = 50

// ClientTorrentsOut is list_client_torrents: one page of what the download
// clients hold, with counts and speeds over all of a client's torrents and
// the number the other filters kept.
type ClientTorrentsOut struct {
	Items       []queue.ClientTorrent `json:"items"`
	NextCursor  string                `json:"nextCursor,omitempty"`
	Total       int                   `json:"total"`
	Matched     int                   `json:"matched"`
	Counts      map[string]int        `json:"counts"`
	DownSpeed   int64                 `json:"downSpeed"`
	UpSpeed     int64                 `json:"upSpeed"`
	Unreachable []domain.ObjectKey    `json:"unreachable,omitempty"`
}

type clientTorrentsArgs struct {
	paging
	Downloader  string  `json:"downloader"`
	Handle      string  `json:"handle"`
	DownloadIDs []int64 `json:"downloadIds"`
	Query       string  `json:"query"`
	Managed     *bool   `json:"managed"`
	Paused      *bool   `json:"paused"`
}

func (s *Service) clientTorrentsTool() Tool {
	return Tool{Name: "list_client_torrents", Title: "Torrents in the download clients",
		Description: "Everything the download clients hold, in every category and whether or not lootarr sent it: a display name, " +
			"state (seeding for completed downloads uploading now), paused, progress, speeds and ETA, active first, then the most " +
			"recently active. Downloads lootarr manages carry their id, media kind, short handle and picture; filter by handle, ids, " +
			"text, managed or paused. A client that cannot be reached shows lootarr's last known state (stale).",
		Input: object(withPaging(map[string]schema{
			"downloader":  str("Only this client (key from list_downloaders)."),
			"handle":      str("Only the download with this short handle (case and a leading # ignored)."),
			"downloadIds": array("Only these downloads of lootarr (at most 50).", integer("A download id.")),
			"query":       str("Only torrents whose release or display name contains this text (case ignored)."),
			"managed":     boolean("Only the downloads lootarr grabbed (true) or only the others (false)."),
			"paused":      boolean("Only paused (true) or only running (false) torrents."),
		})),
		Run: bind(s.listClientTorrents)}
}

func (s *Service) listClientTorrents(ctx context.Context, in clientTorrentsArgs) (Result, error) {
	if _, err := in.offset(); err != nil {
		return Result{}, err
	}
	f, err := torrentFilterOf(in)
	if err != nil {
		return Result{}, err
	}
	list, err := s.d.Downloaders.ClientTorrents(ctx)
	if err != nil {
		return Result{}, err
	}
	all := filterTorrents(list, domain.ObjectKey(in.Downloader))
	kept := slices.DeleteFunc(slices.Clone(all.Torrents), func(t queue.ClientTorrent) bool { return !f.keep(t) })
	p, err := slicePage(kept, in.paging)
	if err != nil {
		return Result{}, err
	}
	out := summarise(all)
	out.Items, out.NextCursor, out.Matched = s.d.Downloaders.Describe(ctx, p.Items), p.NextCursor, len(kept)
	text := countText(len(kept), "torrents in the download clients", out.NextCursor)
	return Result{Text: text, Data: out}, nil
}

// torrentFilter is the filters of list_client_torrents other than the
// client; a zero filter keeps every torrent.
type torrentFilter struct {
	handle  string
	ids     []int64
	query   string
	managed *bool
	paused  *bool
}

// torrentFilterOf validates the filter arguments.
func torrentFilterOf(in clientTorrentsArgs) (torrentFilter, error) {
	f := torrentFilter{ids: in.DownloadIDs, query: strings.ToLower(strings.TrimSpace(in.Query)), managed: in.Managed, paused: in.Paused}
	if in.Handle != "" {
		h, ok := handle.Parse(in.Handle)
		if !ok {
			return f, invalidArg("handle", "not a download handle")
		}
		f.handle = h
	}
	if len(in.DownloadIDs) > maxDownloadIDs {
		return f, invalidArg("downloadIds", "at most 50 ids")
	}
	return f, nil
}

// keep reports whether t passes every filter set (pure).
func (f torrentFilter) keep(t queue.ClientTorrent) bool {
	return f.mine(t) && yesNo(f.managed, t.Download != 0) && yesNo(f.paused, t.Paused) && (f.query == "" || matchesText(t, f.query))
}

// mine applies the handle and id filters, which only lootarr's downloads
// pass.
func (f torrentFilter) mine(t queue.ClientTorrent) bool {
	if f.handle == "" && len(f.ids) == 0 {
		return true
	}
	return t.Download != 0 && (f.handle == "" || t.Handle == f.handle) && (len(f.ids) == 0 || slices.Contains(f.ids, t.Download))
}

// yesNo is a yes/no filter: unset keeps all, else the value must match.
func yesNo(want *bool, v bool) bool { return want == nil || *want == v }

// matchesText looks for lower-case text in the release name and in the
// name read from it (no library read).
func matchesText(t queue.ClientTorrent, text string) bool {
	return strings.Contains(strings.ToLower(t.Name), text) ||
		strings.Contains(strings.ToLower(display.FromRelease(t.Name, t.Kind).String()), text)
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
