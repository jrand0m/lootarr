// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package qbittorrent

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// torrentInfo is the subset of /torrents/info this plugin reads.
type torrentInfo struct {
	Hash         string  `json:"hash"`
	Name         string  `json:"name"`
	Category     string  `json:"category"`
	State        string  `json:"state"`
	Progress     float64 `json:"progress"`
	Size         int64   `json:"size"`
	Downloaded   int64   `json:"downloaded"`
	DLSpeed      int64   `json:"dlspeed"`
	UPSpeed      int64   `json:"upspeed"`
	Ratio        float64 `json:"ratio"`
	ETA          int64   `json:"eta"`
	NumSeeds     int     `json:"num_seeds"`
	NumLeechs    int     `json:"num_leechs"`
	SavePath     string  `json:"save_path"`
	ContentPath  string  `json:"content_path"`
	LastActivity int64   `json:"last_activity"`
	Priority     int     `json:"priority"` // queue position; 0 or -1 outside the queue
	NumComplete  int     `json:"num_complete"`
	InfoHashV1   string  `json:"infohash_v1"`
	HasMetadata  *bool   `json:"has_metadata"`
	Private      *bool   `json:"private"`
	MagnetURI    string  `json:"magnet_uri"`
	CompletionOn int64   `json:"completion_on"`
	SeedingTime  int64   `json:"seeding_time"` // seconds spent seeding
}

// etaInfinity is qBittorrent's "no estimate" value.
const etaInfinity = 8640000

// states covers qBittorrent 4.x and 5.x (5.x renamed paused* to stopped*).
// A finished torrent being checked again (checkingUP, also after "recheck
// on completion") is not complete: its data is still being verified and the
// check can fail, so no import may start before it ends.
var states = map[string]domain.DownloadState{
	"error": domain.StateStalled, "missingFiles": domain.StateStalled,
	"uploading": domain.StateCompleted, "stalledUP": domain.StateCompleted, "pausedUP": domain.StateCompleted,
	"stoppedUP": domain.StateCompleted, "queuedUP": domain.StateCompleted, "checkingUP": domain.StateDownloading,
	"forcedUP":   domain.StateCompleted,
	"allocating": domain.StateDownloading, "downloading": domain.StateDownloading, "metaDL": domain.StateDownloading,
	"forcedMetaDL": domain.StateDownloading, "forcedDL": domain.StateDownloading, "checkingDL": domain.StateDownloading,
	"checkingResumeData": domain.StateDownloading, "moving": domain.StateDownloading,
	"stalledDL": domain.StateStalled,
	"queuedDL":  domain.StateQueued, "pausedDL": domain.StateQueued, "stoppedDL": domain.StateQueued,
}

// warnings explain the states that usually need a fix outside lootarr (a
// full disk, a missing mount, permissions). They are reported as stalled
// with a reason, never as failed, so no blocklist or new search follows.
var warnings = map[string]string{
	"error":        "qBittorrent reports an error for this torrent (often a full disk or a permission problem); fix it and resume the torrent in qBittorrent",
	"missingFiles": "qBittorrent cannot find the files of this torrent (often an unmounted drive); fix it and recheck the torrent in qBittorrent",
}

// seedPhases places the finished states in the client's seeding; every other
// state (unfinished, or a finished torrent being checked) has no seed phase.
var seedPhases = map[string]plugin.SeedPhase{
	"uploading": plugin.SeedActive, "stalledUP": plugin.SeedActive, "forcedUP": plugin.SeedActive,
	"queuedUP": plugin.SeedQueued, "pausedUP": plugin.SeedStopped, "stoppedUP": plugin.SeedStopped,
}

// faults are the states in which the client itself reports a fault.
var faults = map[string]plugin.Fault{"error": plugin.FaultError, "missingFiles": plugin.FaultMissingFiles}

// paused are the states of a torrent stopped by hand.
var paused = map[string]bool{"pausedDL": true, "stoppedDL": true}

// mapState translates a qBittorrent state; unknown states count as queued.
func mapState(s string) domain.DownloadState {
	if st, ok := states[s]; ok {
		return st
	}
	return domain.StateQueued
}

// List returns one snapshot per torrent in the given categories (all torrents
// when none are named). For completed torrents Files holds the content path
// (a file or the torrent's root folder) so the importer can find the payload.
// Paths are mapped into lootarr's view with the pathMap rules.
func (c *Client) List(ctx context.Context, categories []string) ([]plugin.Snapshot, error) {
	if len(categories) == 0 {
		categories = []string{""}
	}
	seen := map[string]bool{}
	var out []plugin.Snapshot
	for _, cat := range categories {
		infos, err := c.info(ctx, cat)
		if err != nil {
			return nil, err
		}
		for _, ti := range infos {
			if !seen[ti.Hash] {
				seen[ti.Hash] = true
				out = append(out, lifecycleFields(queueFields(c.snapshot(ti), ti), ti))
			}
		}
	}
	return out, nil
}

// queueFields adds what queue rotation reads: queue position, paused,
// the swarm's seeders, the v1 hash, privacy and metadata.
func queueFields(s plugin.Snapshot, ti torrentInfo) plugin.Snapshot {
	s.QueuePos, s.Paused, s.SwarmSeeders, s.InfoHashV1 = max(ti.Priority, 0), paused[ti.State], ti.NumComplete, ti.InfoHashV1
	s.Private = ti.Private != nil && *ti.Private
	s.NoMetadata = ti.HasMetadata != nil && !*ti.HasMetadata
	return s
}

// lifecycleFields adds what the torrent lifecycle reads: the magnet link,
// the seed phase, when the download finished, how long it seeded and the
// client's fault.
func lifecycleFields(s plugin.Snapshot, ti torrentInfo) plugin.Snapshot {
	s.Magnet, s.SeedPhase, s.Fault = ti.MagnetURI, seedPhases[ti.State], faults[ti.State]
	s.CompletedOn = unixTime(ti.CompletionOn)
	s.SeedingTime = time.Duration(max(ti.SeedingTime, 0)) * time.Second
	return s
}

// unixTime reads a time in unix seconds; 0 or less means unknown.
func unixTime(sec int64) *time.Time {
	if sec <= 0 {
		return nil
	}
	t := time.Unix(sec, 0).UTC()
	return &t
}

func (c *Client) info(ctx context.Context, category string) ([]torrentInfo, error) {
	q := url.Values{}
	if category != "" {
		q.Set("category", category)
	}
	resp, err := c.get(ctx, "torrents/info", q, maxList)
	if err != nil {
		return nil, err
	}
	var infos []torrentInfo
	if err := json.Unmarshal(resp.Body, &infos); err != nil {
		return nil, plugin.Wrap(plugin.ClassParse, "torrents/info", err)
	}
	return infos, nil
}

func (c *Client) snapshot(ti torrentInfo) plugin.Snapshot {
	s := plugin.Snapshot{
		DownloadID: ti.Hash, Name: ti.Name, Category: ti.Category, State: mapState(ti.State),
		Progress: ti.Progress, Size: ti.Size, Downloaded: ti.Downloaded, Speed: ti.DLSpeed,
		UpSpeed: ti.UPSpeed, Ratio: ti.Ratio,
		Seeders: ti.NumSeeds, Peers: ti.NumLeechs, SavePath: c.local(ti.SavePath), ContentPath: c.local(ti.ContentPath),
		Error: warnings[ti.State],
	}
	if ti.ETA < etaInfinity {
		s.ETASeconds = max(ti.ETA, 0) // a negative estimate reads as none
	}
	s.LastActivityAt = unixTime(ti.LastActivity)
	if s.State == domain.StateCompleted && s.ContentPath != "" {
		s.Files = []string{s.ContentPath}
	}
	return s
}

// exists reports whether the client holds a torrent with this hash. The
// answer is read from the returned rows, never from their count: a client,
// proxy or older build that ignores the hash filter answers with every
// torrent, and treating that as "already added" would silently drop the grab
// of any new torrent once one other torrent is present.
func (c *Client) exists(ctx context.Context, hash string) (bool, error) {
	resp, err := c.get(ctx, "torrents/info", url.Values{"hashes": {hash}}, maxList)
	if err != nil {
		return false, err
	}
	var infos []torrentInfo
	if err := json.Unmarshal(resp.Body, &infos); err != nil {
		return false, plugin.Wrap(plugin.ClassParse, "torrents/info", err)
	}
	for _, ti := range infos {
		if strings.EqualFold(ti.Hash, hash) {
			return true, nil
		}
	}
	return false, nil
}
