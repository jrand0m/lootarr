// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrRestoreNotPending refuses to cancel a restore that already ran.
var ErrRestoreNotPending = errors.New("the restore has already run")

// Mark asks for an archive to be restored on the next start; it replaces a
// restore marked before.
func (s *Service) Mark(name, by string) (Record, error) {
	n, ok := Parse(name)
	if !ok {
		return Record{}, ErrNotFound
	}
	if !n.Kind.Restorable() {
		return Record{}, ErrNotRestorable
	}
	if _, err := os.Stat(filepath.Join(s.dir, n.File)); err != nil {
		return Record{}, ErrNotFound
	}
	prev, had, err := ReadRecord(s.o.DataDir)
	if err != nil {
		return Record{}, err
	}
	rec, err := Mark(recordOrNil(prev, had), n.File, by, s.o.Now().UTC())
	if err != nil {
		return Record{}, err
	}
	if err := WriteRecord(s.o.DataDir, rec); err != nil {
		return Record{}, err
	}
	if had && prev.State == Pending {
		s.o.Log.Info("restore mark replaced", "archive", n.File, "previous", prev.Archive)
	}
	s.o.Log.Info("restore marked for the next start", "archive", n.File)
	return rec, nil
}

func recordOrNil(r Record, ok bool) *Record {
	if !ok {
		return nil
	}
	return &r
}

// Cancel removes a pending restore.
func (s *Service) Cancel() error {
	rec, ok, err := ReadRecord(s.o.DataDir)
	switch {
	case err != nil:
		return err
	case !ok:
		return ErrNoRestore
	case !rec.CanCancel():
		return ErrRestoreNotPending
	}
	if err := RemoveRecord(s.o.DataDir); err != nil {
		return err
	}
	s.o.Log.Info("restore cancelled", "archive", rec.Archive)
	return nil
}

// Restore is the restore record, false when there is none.
func (s *Service) Restore() (Record, bool, error) { return ReadRecord(s.o.DataDir) }
