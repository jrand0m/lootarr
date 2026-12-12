// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"context"
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/unmapped"
)

// MaxCandidates is how many library matches a candidates search adds.
const MaxCandidates = 20

// Candidates are the adoptable targets of one entry: its stored suggestions,
// then up to twenty library items whose title holds q, each resolved to the
// items the file would link. ok is false for an unknown entry.
func (s *Service) Candidates(ctx context.Context, id int64, q string) ([]domain.Suggestion, bool, error) {
	e, ok, err := s.d.Entries.Get(ctx, id)
	if err != nil || !ok {
		return nil, ok, err
	}
	ix, err := s.index(ctx)
	if err != nil {
		return nil, true, err
	}
	out := slices.Clone(e.Suggestions)
	f := unmapped.File{Root: e.Root, Kind: e.Kind, Path: e.Path, Alone: aloneOnDisk(e.Kind, e.Path)}
	for _, t := range ix.Targets(f, q, MaxCandidates) {
		if !slices.ContainsFunc(out, func(s domain.Suggestion) bool { return slices.Equal(refsOf(s), refsOf(t)) }) {
			out = append(out, t)
		}
	}
	return out, true, nil
}
