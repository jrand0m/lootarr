// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"errors"
	"time"
)

// RecordState is where a restore is.
type RecordState string

const (
	Pending  RecordState = "pending"  // marked; applied on the next start
	Applying RecordState = "applying" // the files are being replaced; a crash resumes here
	Done     RecordState = "done"
	Failed   RecordState = "failed" // the current data was kept
)

// ErrTransition refuses a restore step that does not follow the last one.
var ErrTransition = errors.New("the restore is not in a state that allows this")

// Record is the restore marker and, once applied, its outcome. It lives
// beside the database because it must outlive the database it replaces.
type Record struct {
	State         RecordState `json:"state"`
	Archive       string      `json:"archive"`
	RequestedAt   time.Time   `json:"requestedAt"`
	RequestedBy   string      `json:"requestedBy"`
	FinishedAt    *time.Time  `json:"finishedAt,omitempty"`
	BeforeArchive string      `json:"beforeArchive,omitempty"`
	FromVersion   string      `json:"fromVersion,omitempty"`
	SchemaVersion int         `json:"schemaVersion,omitempty"`
	Error         string      `json:"error,omitempty"`
	Reported      bool        `json:"reported,omitempty"`
}

// Mark asks for archive to be restored; it replaces a pending or finished
// record and is refused while a restore is being applied.
func Mark(prev *Record, archive, by string, at time.Time) (Record, error) {
	if prev != nil && prev.State == Applying {
		return Record{}, ErrTransition
	}
	return Record{State: Pending, Archive: archive, RequestedBy: by, RequestedAt: at}, nil
}

// CanCancel reports whether the record is a pending restore.
func (r Record) CanCancel() bool { return r.State == Pending }

// Apply records that the current state is archived as before and the files
// are about to be replaced.
func (r Record) Apply(before string, m Manifest) (Record, error) {
	if r.State != Pending {
		return r, ErrTransition
	}
	r.State, r.BeforeArchive, r.FromVersion, r.SchemaVersion = Applying, before, m.LootarrVersion, m.SchemaVersion
	return r, nil
}

// Finish records a completed restore.
func (r Record) Finish(at time.Time) (Record, error) {
	if r.State != Applying {
		return r, ErrTransition
	}
	r.State, r.FinishedAt = Done, &at
	return r, nil
}

// Fail records why a pending restore was not applied.
func (r Record) Fail(reason string, at time.Time) (Record, error) {
	if r.State != Pending {
		return r, ErrTransition
	}
	r.State, r.Error, r.FinishedAt = Failed, reason, &at
	return r, nil
}

// Report marks a finished outcome as published; false when there is
// nothing (left) to publish.
func (r Record) Report() (Record, bool) {
	if r.Reported || (r.State != Done && r.State != Failed) {
		return r, false
	}
	r.Reported = true
	return r, true
}
