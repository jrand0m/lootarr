// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

// Availability of a recycled file.
const (
	Available   = "available"
	Unavailable = "unavailable" // its root folder is not reachable
	Gone        = "gone"        // the root folder is fine, the file is not there
)

// Reasons a file is in the recycle area.
const (
	ReasonUpgradeReplaced = "upgrade-replaced"
	ReasonItemDeleted     = "item-deleted"
	ReasonRestore         = "restore"
	ReasonAdopt           = "adopt"
)

// RecycledFile is one file in the recycle area.
type RecycledFile struct {
	ID           int64              `json:"id"`
	OriginalPath string             `json:"originalPath"`
	RecyclePath  string             `json:"recyclePath"`
	Items        []domain.EventItem `json:"items"`
	Kind         domain.MediaKind   `json:"kind"`
	Reason       string             `json:"reason"`
	Size         int64              `json:"size"`
	RecycledAt   time.Time          `json:"recycledAt"`
	ExpiresAt    *time.Time         `json:"expiresAt"`
	Kept         bool               `json:"kept"` // the purge is off or in dry-run
	Availability string             `json:"availability"`
	Restorable   bool               `json:"restorable"`
	Occupied     bool               `json:"occupied"` // a file sits at the original path
}

// RecycleSummary sums up the recycle area.
type RecycleSummary struct {
	Count     int    `json:"count"`
	Size      int64  `json:"size"`
	PurgeMode string `json:"purgeMode"`
	KeepDays  int    `json:"keepDays"`
}

// RecycleQuery filters the recycle list; Availability is checked on disk.
type RecycleQuery struct {
	store.RecycleQuery
	Availability string
}

// rowFacts is what the row builder needs from outside: the file system, the
// purge mode, the kinds' modes and the item names.
type rowFacts struct {
	purge     rules.Mode
	reachable func(path string) bool
	exists    func(path string) bool
	size      func(path string) int64
	active    func(domain.MediaKind) bool
	titles    func([]domain.ItemRef) []domain.EventItem
}

// recycledFile builds one row of the recycle area (pure given its facts).
func recycledFile(a store.RuleAction, m moveRecord, f rowFacts) RecycledFile {
	r := RecycledFile{ID: a.ID, OriginalPath: m.From, RecyclePath: m.To, Kind: actionKind(a, m), Reason: reasonOf(a),
		RecycledAt: a.CreatedAt, Kept: f.purge != rules.ModeLive}
	if !r.Kept {
		at := a.CreatedAt.Add(RecycleKeep)
		r.ExpiresAt = &at
	}
	r.Items = recycledItems(a, m, f.titles)
	r.Availability = availability(m.To, f)
	r.Restorable = r.Availability == Available && f.active(r.Kind)
	r.Occupied = f.reachable(m.From) && f.exists(m.From)
	r.Size = sizeOf(a, m.To, f)
	return r
}

// reasonOf says why a file was recycled; an upgrade replace with no
// recorded cause was an upgrade.
func reasonOf(a store.RuleAction) string {
	if a.RuleID == RuleItemDelete {
		return ReasonItemDeleted
	}
	switch a.Evidence["cause"] {
	case CauseRestore:
		return ReasonRestore
	case CauseAdopt:
		return ReasonAdopt
	}
	return ReasonUpgradeReplaced
}

func availability(path string, f rowFacts) string {
	switch {
	case !f.reachable(path):
		return Unavailable
	case !f.exists(path):
		return Gone
	}
	return Available
}

// sizeOf is the recorded size, else the file's own.
func sizeOf(a store.RuleAction, path string, f rowFacts) int64 {
	if n, ok := a.Evidence["size"].(float64); ok {
		return int64(n)
	}
	return f.size(path)
}

// recycledItems names the recycled file's items: the recorded title, else the
// item's name now, else its kind and id.
func recycledItems(a store.RuleAction, m moveRecord, titles func([]domain.ItemRef) []domain.EventItem) []domain.EventItem {
	refs := recycledRefs(a, m)
	if len(refs) == 0 {
		return []domain.EventItem{}
	}
	named := titles(refs)
	if t, ok := a.Evidence["title"].(string); ok && t != "" && len(refs) == 1 {
		named[0].Title = t
	}
	for i := range named {
		if named[i].Title == "" {
			named[i].Title = fallbackTitle(named[i].Ref)
		}
	}
	return named
}

// recycledRefs are the items a recycled file belonged to.
func recycledRefs(a store.RuleAction, m moveRecord) []domain.ItemRef {
	if m.Relink != nil && len(m.Relink.Items) > 0 {
		return m.Relink.Items
	}
	s, _ := a.Evidence["item"].(string)
	kind, id, _ := strings.Cut(s, ":")
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n == 0 {
		return nil
	}
	return []domain.ItemRef{{Kind: domain.MediaKind(kind), ID: n}}
}

var kindNames = map[domain.MediaKind]string{domain.KindMovie: "Movie", domain.KindTV: "Episode", domain.KindMusic: "Track",
	domain.KindBook: "Book"}

// fallbackTitle names an item lootarr no longer knows: "Movie #12".
func fallbackTitle(r domain.ItemRef) string {
	return cmp.Or(kindNames[r.Kind], "Item") + " #" + strconv.FormatInt(r.ID, 10)
}

// facts are the live facts of the recycle list.
func (s *Service) facts(ctx context.Context) rowFacts {
	mode, _ := s.d.Rules.Mode(RuleRecyclePurge)
	return rowFacts{purge: mode, reachable: s.reachable, exists: exists, active: s.d.Modes.Active,
		size: func(p string) int64 {
			if fi, err := os.Lstat(p); err == nil {
				return fi.Size()
			}
			return 0
		},
		titles: func(refs []domain.ItemRef) []domain.EventItem { return s.titles(ctx, refs) }}
}

// Recycled pages the recycle area, newest first.
func (s *Service) Recycled(ctx context.Context, q RecycleQuery) ([]RecycledFile, int64, error) {
	actions, next, err := s.d.RuleStore.Recycled(ctx, q.RecycleQuery)
	if err != nil {
		return nil, 0, err
	}
	f := s.facts(ctx)
	out := []RecycledFile{}
	for _, a := range actions {
		var m moveRecord
		if json.Unmarshal([]byte(a.Undo), &m) != nil {
			continue // not a move: nothing to show
		}
		if r := recycledFile(a, m, f); q.Availability == "" || r.Availability == q.Availability {
			out = append(out, r)
		}
	}
	return out, next, nil
}

// RecycleSummary counts the recycle area and reads the purge mode.
func (s *Service) RecycleSummary(ctx context.Context) (RecycleSummary, error) {
	n, size, err := s.d.RuleStore.RecycledTotals(ctx)
	mode, _ := s.d.Rules.Mode(RuleRecyclePurge)
	return RecycleSummary{Count: n, Size: size, PurgeMode: string(mode), KeepDays: int(RecycleKeep / (24 * time.Hour))}, err
}
