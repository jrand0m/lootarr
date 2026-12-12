// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle_test

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/lifecycle"
)

// media is an importable torrent file of the given class.
func media(path string, c lifecycle.FileClass) lifecycle.FileVerdict {
	return lifecycle.FileVerdict{Path: path, Class: c, Size: 100, Importable: true}
}

// extra is a torrent file lootarr does not import.
func extra(path string, c lifecycle.FileClass) lifecycle.FileVerdict {
	return lifecycle.FileVerdict{Path: path, Class: c, Size: 1}
}

func TestJudge(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files []lifecycle.FileVerdict
		want  lifecycle.Verdict
	}{
		{"no files", nil, lifecycle.VerdictUnknown},
		{"all copies", []lifecycle.FileVerdict{media("a", lifecycle.ClassCopy), media("b", lifecycle.ClassCopy)}, lifecycle.VerdictInLibrary},
		{"all shared", []lifecycle.FileVerdict{media("a", lifecycle.ClassShared)}, lifecycle.VerdictInLibrary},
		{"copy and shared with extras", []lifecycle.FileVerdict{
			media("a", lifecycle.ClassCopy), media("b", lifecycle.ClassShared),
			extra("c", lifecycle.ClassNone), extra("d", lifecycle.ClassCopy), extra("e", lifecycle.ClassShared),
		}, lifecycle.VerdictInLibrary},
		{"an importable file not in the library", []lifecycle.FileVerdict{media("a", lifecycle.ClassCopy), media("b", lifecycle.ClassNone)}, lifecycle.VerdictOnlyCopy},
		{"no importable file", []lifecycle.FileVerdict{extra("a", lifecycle.ClassCopy)}, lifecycle.VerdictOnlyCopy},
		{"a missing file", []lifecycle.FileVerdict{media("a", lifecycle.ClassCopy), extra("b", lifecycle.ClassMissing)}, lifecycle.VerdictUnknown},
		{"missing wins over only-copy", []lifecycle.FileVerdict{media("a", lifecycle.ClassNone), media("b", lifecycle.ClassMissing)}, lifecycle.VerdictUnknown},
		{"a file being checked", []lifecycle.FileVerdict{media("a", lifecycle.ClassCopy), extra("b", lifecycle.ClassChecking)}, lifecycle.VerdictChecking},
		{"checking wins over missing", []lifecycle.FileVerdict{media("a", lifecycle.ClassMissing), media("b", lifecycle.ClassChecking)}, lifecycle.VerdictChecking},
		{"checking wins over only-copy", []lifecycle.FileVerdict{media("a", lifecycle.ClassNone), media("b", lifecycle.ClassChecking)}, lifecycle.VerdictChecking},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := lifecycle.Judge(tc.files); got != tc.want {
				t.Fatalf("Judge = %q, want %q", got, tc.want)
			}
		})
	}
}
