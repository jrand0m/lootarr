// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package overlimits is the "replace files over my limits" rule: it lists
// movie and episode files that lie above their profile (a 4K file under a
// 1080p profile) or are larger than the profile's ceiling, and, when the
// owner switches it to live, chooses a few of them per run for replacing and
// searches for an in-limit release. Nothing above a profile is replaced
// without this rule; the replaced file goes to the recycle bin like any
// upgrade.
package overlimits

import (
	"context"
	"strconv"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rules"
)

// RuleID names the rule.
const RuleID = "overlimits"

// Item is what the rule needs to know about a file's item.
type Item struct {
	Title   string
	Profile decide.QualityProfile
}

// Deps are the rule's reads and actions.
type Deps struct {
	Files func(ctx context.Context) ([]domain.LibraryFile, error)
	File  func(ctx context.Context, id int64) (domain.LibraryFile, bool, error)
	// Item finds a movie or an episode with its profile (false when gone).
	Item func(ctx context.Context, ref domain.ItemRef) (Item, bool)
	// Mark sets or clears a file's "replace although above its profile" mark.
	Mark func(ctx context.Context, id int64, on bool) error
	// Search queues a search for the item.
	Search func(ctx context.Context, ref domain.ItemRef)
}

// Rule is the rule, in dry-run by default: it lists, a live run chooses at
// most five files per run.
func Rule(d Deps) rules.Rule {
	return rules.Rule{ID: RuleID, Mode: rules.ModeDryRun, Cap: 5, Subject: "file",
		Description: "Replaces movie and episode files above your profile's limits (4K, remux or over the size limit) with a release within them",
		Find:        func(ctx context.Context) ([]rules.Candidate, error) { return find(ctx, d) },
		Recheck: func(ctx context.Context, c rules.Candidate) (bool, error) {
			_, _, ok, err := over(ctx, d, c.Key)
			return ok, err
		},
		Act: func(ctx context.Context, c rules.Candidate) (string, error) {
			return act(ctx, d, c.Key)
		},
		Undo: func(ctx context.Context, payload string) error {
			id, err := strconv.ParseInt(payload, 10, 64)
			if err != nil {
				return err
			}
			return d.Mark(ctx, id, false)
		},
	}
}

func find(ctx context.Context, d Deps) ([]rules.Candidate, error) {
	files, err := d.Files(ctx)
	if err != nil {
		return nil, err
	}
	var out []rules.Candidate
	for _, f := range files {
		if it, why := check(ctx, d, f); why != "" {
			out = append(out, candidate(f, it, why))
		}
	}
	return out, nil
}

// check says why a file is over its item's limits ("" when it is not, it
// is already chosen, or it is not a movie or episode file).
func check(ctx context.Context, d Deps, f domain.LibraryFile) (Item, string) {
	if f.Replace || (f.Item.Kind != domain.KindMovie && f.Item.Kind != domain.KindTV) {
		return Item{}, ""
	}
	it, ok := d.Item(ctx, f.Item)
	if !ok {
		return Item{}, ""
	}
	return it, it.Profile.OverLimits(f)
}

func candidate(f domain.LibraryFile, it Item, why string) rules.Candidate {
	limit, _ := it.Profile.Ceiling(f.Item.Kind)
	return rules.Candidate{Key: strconv.FormatInt(f.ID, 10), Ops: []string{"choose", "search"},
		Evidence: map[string]any{"title": it.Title, "path": f.Path, "quality": f.Quality, "size": f.Size, "limit": limit,
			"reason": why, "profile": it.Profile.Spec().Name}}
}

// over re-reads a candidate file and says whether it is still over its limits.
func over(ctx context.Context, d Deps, key string) (domain.LibraryFile, Item, bool, error) {
	id, err := strconv.ParseInt(key, 10, 64)
	if err != nil {
		return domain.LibraryFile{}, Item{}, false, err
	}
	f, ok, err := d.File(ctx, id)
	if err != nil || !ok {
		return f, Item{}, false, err
	}
	it, why := check(ctx, d, f)
	return f, it, why != "", nil
}

// act chooses the file for replacing and searches its item; the undo
// payload is the file id.
func act(ctx context.Context, d Deps, key string) (string, error) {
	f, _, ok, err := over(ctx, d, key)
	if err != nil || !ok {
		return "", err
	}
	if err := d.Mark(ctx, f.ID, true); err != nil {
		return "", err
	}
	d.Search(ctx, f.Item)
	return key, nil
}
