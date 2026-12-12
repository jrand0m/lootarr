// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package unmapped holds the rules for media files that sit in root folders
// while no library file record holds them: which files count, what each one
// probably is (from its file and folder names only), and how one scan's
// findings change the stored list.
package unmapped

import (
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/music"
)

// extrasDirs hold bonus material that belongs to no item.
var extrasDirs = map[string]bool{"extras": true, "featurettes": true, "behind the scenes": true, "deleted scenes": true,
	"interviews": true, "trailers": true, "shorts": true}

// Skip decides whether a walk of a root folder passes over an entry, and
// what to return for it: hidden entries (the recycle folder too), NAS and OS
// clutter, partial downloads, sample and extras folders.
func Skip(de fs.DirEntry) (bool, error) {
	if de.IsDir() && extrasDirs[strings.ToLower(de.Name())] {
		return true, filepath.SkipDir
	}
	return importer.SkipEntry(de)
}

// IsMedia reports whether a file in a root folder of the kind is a media
// file of that kind: a video (samples excluded) for movies and TV, an audio
// file for music. Book root folders list nothing until books can be matched.
func IsMedia(kind domain.MediaKind, name string) bool {
	switch kind {
	case domain.KindMovie, domain.KindTV:
		return importer.Classify(name, 0, 0, decide.PayloadPolicy{}) == importer.ClassVideo
	case domain.KindMusic:
		return music.IsAudio(name)
	}
	return false
}

// Scanned reports whether root folders of the kind are scanned.
func Scanned(kind domain.MediaKind) bool { return kind != domain.KindBook }
