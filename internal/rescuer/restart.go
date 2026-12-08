// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"context"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/store"
)

// resume settles a priority a restart interrupted: a grab saved before it
// was sent is adopted when it reached lootarr's queue, recorded when only
// the client holds it, and sent once when nobody has it. The clock re-anchors
// on its next reading, so the downtime is not counted.
func (s *Service) resume(ctx context.Context, p rescue.Priority) {
	if p.Pending == nil {
		return
	}
	if d, ok := s.adoptable(ctx, p); ok {
		s.adopt(ctx, p, d)
		return
	}
	c, u, err := s.pick(ctx, p, p.Pending.ReleaseID)
	if err != nil {
		p.Pending = nil
		s.warn("save", s.save(ctx, p))
		return
	}
	h := automation.HintGrab{Override: true, Confirm: true}
	if id, held := s.held(ctx, p); held {
		h.Held = id
	}
	_, err = s.switchTo(ctx, p, c, u, h, "automation")
	s.warn("resume grab", err)
}

// timeSlack allows for clocks that disagree by a little.
const timeSlack = 2 * time.Second

// adoptable is a download grabbed after the pending grab was saved that
// carries its release.
func (s *Service) adoptable(ctx context.Context, p rescue.Priority) (store.StoredDownload, bool) {
	all, err := s.d.Queue.Unfinished(ctx)
	s.warn("unfinished", err)
	for _, d := range all {
		if d.ID != p.DownloadID && !d.AddedAt.Before(p.Pending.At.Add(-timeSlack)) && samePending(d, p.Pending) {
			return d, true
		}
	}
	return store.StoredDownload{}, false
}

func samePending(d store.StoredDownload, pg *rescue.Pending) bool {
	return d.Title == pg.Title || (pg.InfoHash != "" && strings.EqualFold(d.DownloadID, pg.InfoHash))
}

// adopt switches the priority to a download its interrupted grab made.
func (s *Service) adopt(ctx context.Context, p rescue.Priority, d store.StoredDownload) {
	lvl, err := s.d.Queue.Level(ctx, d)
	s.warn("level", err)
	c := rescue.Cand{Level: lvl, Key: strings.ToLower(d.DownloadID)}
	c.Release.Title = d.Title
	s.switched(ctx, p, d, c, nil, "automation")
}

// held is the client id of the pending release when the client holds it.
func (s *Service) held(ctx context.Context, p rescue.Priority) (string, bool) {
	cats := []string{}
	if d, ok, err := s.d.Queue.Download(ctx, p.DownloadID); err == nil && ok {
		cats = append(cats, d.Category)
	}
	return s.d.Mover.Holds(ctx, p.Downloader, cats, p.Pending.InfoHash)
}
