// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"context"
	"errors"
	"os"
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/importer"
)

// MaxBatch is how many entries one adopt or ignore call takes.
const MaxBatch = 100

// NoSuggestion is the outcome of an entry adopted without items and
// without a suggestion.
const NoSuggestion = "no-suggestion"

// ErrBatch is a call with no entries or more than MaxBatch.
var ErrBatch = errors.New("send between 1 and 100 entries")

// AdoptEntry asks to adopt one entry, for its top suggestion when Items is empty.
type AdoptEntry struct {
	ID    int64            `json:"id"`
	Items []domain.ItemRef `json:"items,omitempty"`
}

// AdoptResult is what adopting one entry did.
type AdoptResult struct {
	ID int64 `json:"id"`
	importer.AdoptResult
}

// Adopt links each entry's file to its items where it lies. An adopted
// entry leaves the list and is announced; any other outcome leaves it as
// it was.
func (s *Service) Adopt(ctx context.Context, entries []AdoptEntry, replace bool, actor string) ([]AdoptResult, error) {
	if len(entries) == 0 || len(entries) > MaxBatch {
		return nil, ErrBatch
	}
	out := make([]AdoptResult, 0, len(entries))
	for _, req := range entries {
		res, err := s.adoptOne(ctx, req, replace, actor)
		if err != nil {
			return out, err
		}
		out = append(out, AdoptResult{ID: req.ID, AdoptResult: res})
	}
	return out, nil
}

func (s *Service) adoptOne(ctx context.Context, req AdoptEntry, replace bool, actor string) (importer.AdoptResult, error) {
	e, ok, err := s.d.Entries.Get(ctx, req.ID)
	if err != nil {
		return importer.AdoptResult{}, err
	}
	refs, conf := target(e, req.Items)
	switch {
	case !ok:
		return changed("the file is no longer listed"), nil
	case len(refs) == 0:
		return importer.AdoptResult{Outcome: NoSuggestion, Message: "pick the items this file belongs to"}, nil
	case s.d.Probe(e.Root) != nil:
		return changed("the root folder is not reachable"), nil
	case !sameFile(e):
		return changed("the file changed since the last scan"), nil
	}
	res := s.d.Importer.Adopt(ctx, importer.AdoptRequest{Path: e.Path, Items: refs, Replace: replace, Actor: actor, Cause: importer.CauseAdopt})
	if res.Outcome != importer.AdoptAdopted {
		return res, nil
	}
	if err := s.write(func() error { return s.d.Entries.Delete(ctx, e.ID) }); err != nil {
		return res, err
	}
	data := domain.UnmappedEventData{Path: e.Path, Root: e.Root, Confidence: string(conf)}
	if len(res.Replaced) > 0 {
		data.ReplacedPath = res.Replaced[0]
	}
	s.publish(domain.EvUnmappedAdopted, actor, res.Items, data)
	return res, nil
}

// target is what an entry is adopted for: the asked items, else its top
// suggestion, with that suggestion's confidence.
func target(e domain.UnmappedEntry, asked []domain.ItemRef) ([]domain.ItemRef, domain.Confidence) {
	if len(asked) > 0 {
		for _, sg := range e.Suggestions {
			if slices.Equal(refsOf(sg), asked) {
				return asked, sg.Confidence
			}
		}
		return asked, domain.ConfidenceNone
	}
	if len(e.Suggestions) == 0 {
		return nil, domain.ConfidenceNone
	}
	return refsOf(e.Suggestions[0]), e.Suggestions[0].Confidence
}

// refsOf are the items a suggestion links.
func refsOf(sg domain.Suggestion) []domain.ItemRef {
	refs := make([]domain.ItemRef, len(sg.Items))
	for i, it := range sg.Items {
		refs[i] = it.Ref
	}
	return refs
}

// sameFile reports whether the file is still what the scan saw.
func sameFile(e domain.UnmappedEntry) bool {
	fi, err := os.Lstat(e.Path)
	return err == nil && fi.Mode().IsRegular() && fi.Size() == e.Size
}

func changed(msg string) importer.AdoptResult {
	return importer.AdoptResult{Outcome: importer.AdoptStateChanged, Message: msg}
}
