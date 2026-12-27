// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import (
	"context"
	"errors"
	"strings"
	"time"
)

// StorageHealthType is the health type of storage lootarr waits for.
const StorageHealthType = "storage"

// Storage answers whether the storage behind a media kind's library and
// behind the given paths is there; nil means it always is. The error is a
// StorageAwayError. An empty kind or path asks about nothing.
type Storage func(kind MediaKind, paths ...string) error

// Check asks for the kind's library and the paths.
func (s Storage) Check(kind MediaKind, paths ...string) error {
	if s == nil {
		return nil
	}
	return s(kind, paths...)
}

// MayTouchFiles says whether files of a kind's library may change now: the
// kind is active and its storage is there.
func MayTouchFiles(kind MediaKind, modes Modes, storage Storage) error {
	if err := modes.CheckActive(kind); err != nil {
		return err
	}
	return storage.Check(kind)
}

// MaySearch says whether lootarr may look for new releases of a kind to
// grab: the kind is not disabled and its storage is there.
func MaySearch(kind MediaKind, modes Modes, storage Storage) error {
	if err := modes.Usable(kind); err != nil {
		return err
	}
	return storage.Check(kind)
}

// StorageReturn is when the storage of a kind and the paths was last back from
// an outage: idle time before it says nothing about a download.
type StorageReturn func(kind MediaKind, paths ...string) time.Time

// Of asks for a kind's library and the paths; zero = never lost.
func (s StorageReturn) Of(kind MediaKind, paths ...string) time.Time {
	if s == nil {
		return time.Time{}
	}
	return s(kind, paths...)
}

// StorageNow is Storage after a fresh look at the folders, for something that
// just failed.
type StorageNow func(ctx context.Context, kind MediaKind, paths ...string) error

// Check looks at the kind's library and the paths.
func (s StorageNow) Check(ctx context.Context, kind MediaKind, paths ...string) error {
	if s == nil {
		return nil
	}
	return s(ctx, kind, paths...)
}

// AwayFolder is a folder lootarr waits for, with the reason in plain words.
type AwayFolder struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

func (f AwayFolder) String() string { return f.Path + " " + f.Reason }

// ErrStorageAway is what every StorageAwayError wraps.
var ErrStorageAway = errors.New("waiting for storage")

// StorageAwayError says an action waits because its storage is away.
type StorageAwayError struct{ Folders []AwayFolder }

func (e StorageAwayError) Error() string {
	return ErrStorageAway.Error() + ": " + FolderList(e.Folders)
}

func (e StorageAwayError) Unwrap() error { return ErrStorageAway }

// FolderList names folders with their reasons in one line.
func FolderList(folders []AwayFolder) string {
	var b strings.Builder
	for i, f := range folders {
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(f.String())
	}
	return b.String()
}

// StorageEventData is the data of storage.away and storage.back.
type StorageEventData struct {
	Folders []AwayFolder `json:"folders,omitempty"`
}

// Paths names the folders of the event.
func (d StorageEventData) Paths() []string {
	out := make([]string, len(d.Folders))
	for i, f := range d.Folders {
		out[i] = f.Path
	}
	return out
}
