// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"regexp"
	"strconv"
	"time"
)

// Name is a parsed backup file name.
type Name struct {
	File          string
	Kind          Kind
	At            time.Time
	SchemaVersion int // a pre-migration copy names the schema it was written for
}

const stamp = "20060102T150405Z"

var (
	archiveName = regexp.MustCompile(`^lootarr-(\d{8}T\d{6}Z)-(scheduled|manual|pre-restore)(?:-\d+)?\.tar\.gz$`)
	preMigName  = regexp.MustCompile(`^lootarr-pre-v(\d+)-(\d{8}T\d{6})\.db$`)
	oldCopyName = regexp.MustCompile(`^lootarr-(\d{8}T\d{6}\.\d{3})\.db$`)
)

// Format names an archive of kind written at at (UTC, to the second).
func Format(kind Kind, at time.Time) string {
	return "lootarr-" + at.UTC().Format(stamp) + "-" + string(kind) + ".tar.gz"
}

// Unique is Format with -2, -3, … before the extension while taken says the
// name is in use.
func Unique(kind Kind, at time.Time, taken func(string) bool) string {
	name := Format(kind, at)
	base := name[:len(name)-len(".tar.gz")]
	for n := 2; taken(name); n++ {
		name = base + "-" + strconv.Itoa(n) + ".tar.gz"
	}
	return name
}

// Parse reads a backup file name; anything else (paths, partial files, other
// shapes) is refused.
func Parse(file string) (Name, bool) {
	if m := archiveName.FindStringSubmatch(file); m != nil {
		at, _ := time.Parse(stamp, m[1]) // the pattern admits only digits
		return Name{File: file, Kind: Kind(m[2]), At: at}, true
	}
	if m := preMigName.FindStringSubmatch(file); m != nil {
		v, err := strconv.Atoi(m[1])
		at, err2 := time.Parse("20060102T150405", m[2])
		return Name{File: file, Kind: PreMigration, At: at, SchemaVersion: v}, err == nil && err2 == nil
	}
	if m := oldCopyName.FindStringSubmatch(file); m != nil {
		at, err := time.Parse("20060102T150405.000", m[1])
		return Name{File: file, Kind: PreMigration, At: at}, err == nil
	}
	return Name{}, false
}
