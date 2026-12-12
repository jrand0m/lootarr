// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package qbittorrent

import (
	"context"
	"encoding/json"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/plugin"
)

var _ plugin.SetupReader = (*Client)(nil)

// preferences is the subset of app/preferences this plugin reads.
type preferences struct {
	SavePath              string  `json:"save_path"`
	DHT                   *bool   `json:"dht"`
	MaxRatioEnabled       bool    `json:"max_ratio_enabled"`
	MaxRatio              float64 `json:"max_ratio"`
	MaxSeedingTimeEnabled bool    `json:"max_seeding_time_enabled"`
	MaxSeedingTime        int     `json:"max_seeding_time"` // minutes
	MaxInactiveEnabled    bool    `json:"max_inactive_seeding_time_enabled"`
	MaxInactive           int     `json:"max_inactive_seeding_time"` // minutes
	LimitAction           int     `json:"max_ratio_act"`
}

// What qBittorrent does when a torrent reaches a share limit: stop (pause in
// 4.x), remove, turn on super seeding, or remove with its files.
const (
	actRemove      = 1
	actRemoveFiles = 3
)

func (c *Client) preferences(ctx context.Context) (preferences, error) {
	var prefs preferences
	resp, err := c.get(ctx, "app/preferences", nil, maxSmall)
	if err != nil {
		return prefs, err
	}
	if err := json.Unmarshal(resp.Body, &prefs); err != nil {
		return prefs, plugin.Wrap(plugin.ClassParse, "app/preferences", err)
	}
	return prefs, nil
}

// Setup reads the share-limit action, the seeding-time limit and the folders qBittorrent saves
// lootarr's downloads into.
func (c *Client) Setup(ctx context.Context) (plugin.ClientSetup, error) {
	prefs, err := c.preferences(ctx)
	if err != nil {
		return plugin.ClientSetup{}, err
	}
	cs := plugin.ClientSetup{RemovesAtLimit: removesAtLimit(prefs), SeedingTimeLimit: seedingTimeLimit(prefs)}
	for _, p := range c.categoryPaths(ctx, prefs.SavePath) {
		cs.SavePaths = append(cs.SavePaths, c.local(p))
	}
	sort.Strings(cs.SavePaths)
	return cs, nil
}

// removesAtLimit names the share limits at which qBittorrent removes a
// torrent; "" when it stops, super-seeds or has no limit on.
func removesAtLimit(p preferences) string {
	if p.LimitAction != actRemove && p.LimitAction != actRemoveFiles {
		return ""
	}
	var limits []string
	if p.MaxRatioEnabled {
		limits = append(limits, "ratio "+strconv.FormatFloat(p.MaxRatio, 'f', -1, 64))
	}
	if p.MaxSeedingTimeEnabled {
		limits = append(limits, "a seeding time of "+strconv.Itoa(p.MaxSeedingTime)+" minutes")
	}
	if p.MaxInactiveEnabled {
		limits = append(limits, "an inactive seeding time of "+strconv.Itoa(p.MaxInactive)+" minutes")
	}
	return strings.Join(limits, " or ")
}

// seedingTimeLimit is the global seeding-time limit; 0 when it is off.
func seedingTimeLimit(p preferences) time.Duration {
	if !p.MaxSeedingTimeEnabled {
		return 0
	}
	return time.Duration(max(p.MaxSeedingTime, 0)) * time.Minute
}

// refuseUnreachableMagnet refuses a magnet without trackers while DHT is
// off: qBittorrent could never fetch its metadata. Unreadable preferences
// let the magnet through.
func (c *Client) refuseUnreachableMagnet(ctx context.Context, magnet string) error {
	if magnet == "" || hasTracker(magnet) {
		return nil
	}
	if prefs, err := c.preferences(ctx); err == nil && prefs.DHT != nil && !*prefs.DHT {
		return plugin.Errorf(plugin.ClassConfig, "the magnet link names no tracker and DHT is off in qBittorrent, so it could never start; turn DHT on in qBittorrent or pick another release")
	}
	return nil
}

func hasTracker(magnet string) bool {
	u, err := url.Parse(magnet)
	return err == nil && len(u.Query()["tr"]) > 0
}
