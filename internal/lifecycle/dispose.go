// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle

import (
	"path/filepath"
	"slices"
	"strings"
)

// Mode is how a torrent leaves its client.
type Mode string

const (
	ModeClientDeletes Mode = "client-deletes"           // the client removes the torrent with its files
	ModeOwnDeletes    Mode = "torrent-only-own-deletes" // the client removes the torrent; lootarr deletes Delete
	ModeTorrentOnly   Mode = "torrent-only"             // the client removes the torrent; no file is deleted
	ModeKeep          Mode = "keep"                     // the torrent stays
)

// Disposal is the plan for a torrent's files when it is removed.
type Disposal struct {
	Mode   Mode
	Delete []FileVerdict
	Kept   []FileVerdict
	Why    string // why the torrent stays (ModeKeep)
}

// Dispose plans which files go with a torrent. A library file is never
// deleted: a file the library shares or one under a root folder is kept. A
// finished torrent goes only when its media is in the library; then its
// copies and every extra are deleted. A given-up torrent loses every file the
// library does not share. A missing file is neither deleted nor kept, and the
// client deletes only when every file is deletable.
func Dispose(files []FileVerdict, givenUp bool, roots []string, savePath string) Disposal {
	if v := Judge(files); !givenUp && v != VerdictInLibrary {
		return Disposal{Mode: ModeKeep, Kept: files, Why: keepReasons[v]}
	}
	var d Disposal
	missing := false
	for _, f := range files {
		switch {
		case f.Class == ClassShared || underAny(filepath.Join(savePath, f.Path), roots):
			d.Kept = append(d.Kept, f)
		case f.Class == ClassMissing:
			missing = true
		default:
			d.Delete = append(d.Delete, f)
		}
	}
	d.Mode = modeOf(d, missing)
	return d
}

func modeOf(d Disposal, missing bool) Mode {
	switch {
	case len(d.Kept) == 0 && !missing:
		return ModeClientDeletes
	case len(d.Delete) > 0:
		return ModeOwnDeletes
	}
	return ModeTorrentOnly
}

// underAny reports a path equal to or below any of the root folders.
func underAny(path string, roots []string) bool {
	return slices.ContainsFunc(roots, func(root string) bool {
		rel, err := filepath.Rel(root, path)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	})
}
