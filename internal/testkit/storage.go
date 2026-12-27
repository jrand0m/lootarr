// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package testkit

import (
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
)

// AwayError is what storage taken away by TakeAway answers.
func AwayError(folder string) error {
	return domain.StorageAwayError{Folders: []domain.AwayFolder{{Path: folder, Reason: "is missing"}}}
}

// TakeAway is storage that is away while gone is set: folder with
// everything in it, and the library of the kinds named.
func TakeAway(gone *bool, folder string, kinds ...domain.MediaKind) domain.Storage {
	return func(kind domain.MediaKind, paths ...string) error {
		if !*gone {
			return nil
		}
		if slices.Contains(kinds, kind) || slices.ContainsFunc(paths, within(folder)) {
			return AwayError(folder)
		}
		return nil
	}
}

func within(folder string) func(string) bool {
	return func(p string) bool { return p != "" && strings.HasPrefix(p+"/", folder+"/") }
}
