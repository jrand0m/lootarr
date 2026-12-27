// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotator

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

// RuleDeadRelease gives up releases the rotation proved dead.
const RuleDeadRelease = "deadrelease"

// DeadReleaseRule is the rule: a waiting download that failed enough trials,
// has not progressed for two days and whose fresh scrape shows no seeder is
// first offered to the peer fallback, else removed with its files, its
// release blocklisted and its items searched again.
func (s *Service) DeadReleaseRule() rules.Rule {
	return rules.Rule{ID: RuleDeadRelease, Mode: rules.ModeDryRun, Cap: 5, Subject: "download",
		Description: "Gives up a torrent proven to have no seeders: removes it, blocklists the release and searches again",
		Find:        s.findDead,
		Recheck: func(ctx context.Context, c rules.Candidate) (bool, error) {
			_, ok, err := s.dead(ctx, c.Key)
			return ok, err
		},
		Act: s.giveUp,
	}
}

func (s *Service) findDead(ctx context.Context) ([]rules.Candidate, error) {
	list, recs, err := s.state(ctx)
	if err != nil {
		return nil, err
	}
	var out []rules.Candidate
	marks := s.marks()
	for _, d := range list {
		if r, ok := recs[d.ID]; ok && !rescued(marks, d.ID) && s.isDead(ctx, d, r) {
			out = append(out, rules.Candidate{Key: strconv.FormatInt(d.ID, 10), Ops: []string{"remove", "blocklist", "search"},
				Evidence: map[string]any{"title": d.Title, "trials": r.Trials, "scrapeSeeds": r.ScrapeSeeds,
					"lastProgress": r.ProgressAt, "firstSeen": r.FirstSeen, "hoursWithoutProgress": s.hoursIdle(r), "limits": deadLimits}})
		}
	}
	return out, nil
}

// deadLimits are the thresholds a dead release crossed, keyed like its evidence.
var deadLimits = map[string]any{"trials": rotation.DeadTrials, "hoursWithoutProgress": int(rotation.DeadAfter.Hours()), "scrapeSeeds": 0}

// hoursIdle is how long a download has shown no progress, in whole hours.
func (s *Service) hoursIdle(r rotation.Record) int {
	last := r.ProgressAt
	if last.IsZero() {
		last = r.FirstSeen
	}
	return int(s.d.Now().Sub(last).Hours())
}

func (s *Service) state(ctx context.Context) ([]store.StoredDownload, map[int64]rotation.Record, error) {
	list, err := s.eligible(ctx)
	if err != nil {
		return nil, nil, err
	}
	recs, err := s.d.Store.All(ctx)
	return s.present(list), recs, err
}

func (s *Service) isDead(ctx context.Context, d store.StoredDownload, r rotation.Record) bool {
	fb := s.d.Fallback()
	c := rotation.Candidate{Record: r, Live: rotation.Live{Seeders: max(d.Seeders, 0)}}
	back := s.d.ReturnedAt.Of(d.Kind, d.SavePath)
	return rotation.Dead(c, s.d.Now()) && s.d.Now().Sub(back) >= rotation.DeadAfter && (fb == nil || !fb.Replacing(ctx, d.ID))
}

// dead re-reads a candidate right before acting.
func (s *Service) dead(ctx context.Context, key string) (store.StoredDownload, bool, error) {
	id, err := strconv.ParseInt(key, 10, 64)
	if err != nil {
		return store.StoredDownload{}, false, err
	}
	list, recs, err := s.state(ctx)
	if err != nil {
		return store.StoredDownload{}, false, err
	}
	for _, d := range list {
		if r, ok := recs[d.ID]; ok && d.ID == id {
			return d, !rescued(s.marks(), id) && s.isDead(ctx, d, r), nil
		}
	}
	return store.StoredDownload{}, false, nil
}

func (s *Service) giveUp(ctx context.Context, c rules.Candidate) (string, error) {
	d, ok, err := s.dead(ctx, c.Key)
	if err != nil || !ok {
		return "", err
	}
	if fb := s.d.Fallback(); fb != nil && fb.TakeOver(ctx, d, automation.StallFinding{Rule: RuleDeadRelease}) {
		return "", nil
	}
	return "", s.d.Remove(ctx, d.ID, fmt.Sprintf("no seeders after %v trials", c.Evidence["trials"]))
}
