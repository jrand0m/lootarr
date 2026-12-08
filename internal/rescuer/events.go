// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
)

// Events reports the events the rescuer follows (a bus filter).
func Events(t domain.EventType) bool {
	switch t {
	case domain.EvImportCompleted, domain.EvDownloadFailed, domain.EvDownloadRemoved, domain.EvItemDeleted,
		domain.EvItemUpdated, domain.EvMediaKindMode:
		return true
	}
	return false
}

// OnEvent ends priorities and races: the first import of a group member
// wins, a download that fails or is removed leaves its group, and an item
// removed or unmonitored, or a kind no longer active, ends its priorities.
func (s *Service) OnEvent(ctx context.Context, ev domain.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch ev.Type {
	case domain.EvImportCompleted:
		var o domain.ImportOutcome
		if decode(ev.Data, &o) {
			s.imported(ctx, o)
		}
	case domain.EvDownloadFailed, domain.EvDownloadRemoved:
		var d domain.DownloadEventData
		if decode(ev.Data, &d) {
			s.gone(ctx, d.DownloadID, ev.Type)
		}
	case domain.EvItemDeleted, domain.EvItemUpdated:
		s.itemChanged(ctx, ev)
	case domain.EvMediaKindMode:
		var m domain.ModeEventData
		if decode(ev.Data, &m) && m.To != domain.ModeActive {
			s.endWhere(ctx, func(p rescue.Priority) bool { return p.Kind == m.Kind }, WhyNotActive)
		}
	}
}

func decode(data, out any) bool {
	b, err := json.Marshal(data)
	return err == nil && json.Unmarshal(b, out) == nil
}

// imported: the download's group is won; its priority (or one whose every
// link is now imported, e.g. a peer's copy) ends.
func (s *Service) imported(ctx context.Context, o domain.ImportOutcome) {
	group, inGroup := s.groups[o.DownloadID]
	if inGroup {
		s.win(ctx, group.Group, o.DownloadID)
	}
	done := o.Imported()
	s.endWhere(ctx, func(p rescue.Priority) bool {
		return p.DownloadID == o.DownloadID || (inGroup && p.ID == group.Group) || rescue.Covers(p.Links, done)
	}, WhyImported)
}

// win removes every other member of the group with its files (superseded:
// no blocklist, no new search) and dissolves the group.
func (s *Service) win(ctx context.Context, group, winner int64) {
	members := s.members(group)
	for _, id := range members {
		if id != winner {
			s.warn("remove the loser", s.d.Queue.Supersede(ctx, id, "imported first: download "+itoa(winner)))
		}
	}
	s.leave(ctx, members...)
}

func (s *Service) members(group int64) []int64 {
	var out []int64
	for id, m := range s.groups {
		if m.Group == group {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// leave takes downloads out of their groups; a group of one is dissolved.
func (s *Service) leave(ctx context.Context, ids ...int64) {
	var gone []int64
	for _, id := range ids {
		if m, ok := s.groups[id]; ok {
			gone = append(gone, id)
			delete(s.groups, id)
			if rest := s.members(m.Group); len(rest) == 1 {
				gone = append(gone, rest[0])
				delete(s.groups, rest[0])
			}
		}
	}
	if len(gone) > 0 {
		s.warn("leave", s.d.Store.DeletePairs(ctx, gone))
		s.remark()
	}
}

// gone: a download failed or was removed; its priority ends.
func (s *Service) gone(ctx context.Context, id int64, t domain.EventType) {
	s.leave(ctx, id)
	why := WhyRemoved
	if t == domain.EvDownloadFailed {
		why = WhyFailed
	}
	s.endWhere(ctx, func(p rescue.Priority) bool { return p.DownloadID == id }, why)
}

// itemChanged ends the priorities of a removed or unmonitored item.
func (s *Service) itemChanged(ctx context.Context, ev domain.Event) {
	var data domain.ItemEventData
	decode(ev.Data, &data)
	why := WhyRemoved
	if ev.Type == domain.EvItemUpdated {
		if data.Monitored || !slices.ContainsFunc(data.Changed, func(c string) bool { return strings.HasPrefix(c, "monitor") }) {
			return
		}
		why = WhyUnmonitored
	}
	for _, it := range ev.Items {
		ref := it.Ref
		s.endWhere(ctx, func(p rescue.Priority) bool { return p.Item.Ref == ref || slices.Contains(p.Links, ref) }, why)
	}
}

func (s *Service) endWhere(ctx context.Context, match func(rescue.Priority) bool, why string) {
	for _, p := range s.sorted() {
		if match(p) {
			s.warn("end", s.end(ctx, p, "automation", why))
		}
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }
