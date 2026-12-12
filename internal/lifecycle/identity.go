// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle

import (
	"slices"
	"time"
)

// FileClass is how one torrent file relates to the library.
type FileClass string

const (
	ClassShared   FileClass = "shared"   // the library's own file on disk (same path, hardlink, symlink)
	ClassCopy     FileClass = "copy"     // the library holds a separate file with equal content
	ClassNone     FileClass = "none"     // the library holds no such file
	ClassMissing  FileClass = "missing"  // the file is not on disk
	ClassChecking FileClass = "checking" // the content comparison has not finished
)

// FileVerdict is the identity check of one torrent file.
type FileVerdict struct {
	Path        string    `json:"p"` // torrent file, relative to the save path
	Class       FileClass `json:"c"`
	LibraryFile int64     `json:"l,omitempty"` // library file id for shared/copy
	Size        int64     `json:"s"`
	ModTime     time.Time `json:"m"`            // torrent side
	LibModTime  time.Time `json:"lm,omitempty"` // library side
	Importable  bool      `json:"i,omitempty"`  // media lootarr imports (video, audio, book); false = extra
}

// Verdict is the identity check of a whole torrent.
type Verdict string

const (
	VerdictNone      Verdict = "" // not checked yet
	VerdictInLibrary Verdict = "in-library"
	VerdictOnlyCopy  Verdict = "only-copy"
	VerdictUnknown   Verdict = "unknown"
	VerdictChecking  Verdict = "checking"
)

// keepReasons says, in plain words, why a torrent with this verdict stays.
var keepReasons = map[Verdict]string{
	VerdictNone:     "checking files",
	VerdictChecking: "checking files",
	VerdictOnlyCopy: "only copy: the library does not hold these files",
	VerdictUnknown:  "files missing or not visible",
}

// Judge folds the file verdicts into the torrent's: checking while any file
// is being compared; unknown when any file is missing or there are none;
// only-copy when an importable file is not in the library or no file is
// importable; in-library otherwise.
func Judge(files []FileVerdict) Verdict {
	switch {
	case hasClass(files, ClassChecking):
		return VerdictChecking
	case len(files) == 0 || hasClass(files, ClassMissing):
		return VerdictUnknown
	case !slices.ContainsFunc(files, importable) || slices.ContainsFunc(files, notInLibrary):
		return VerdictOnlyCopy
	}
	return VerdictInLibrary
}

// pending reports a verdict that is not known yet.
func pending(v Verdict) bool { return v == VerdictNone || v == VerdictChecking }

func hasClass(files []FileVerdict, c FileClass) bool {
	return slices.ContainsFunc(files, func(f FileVerdict) bool { return f.Class == c })
}

func importable(f FileVerdict) bool { return f.Importable }

func notInLibrary(f FileVerdict) bool { return f.Importable && f.Class == ClassNone }
