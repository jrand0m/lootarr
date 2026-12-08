// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"errors"
	"fmt"
	"io/fs"
	"syscall"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Reason codes of an import that could not place or record its files. Each
// one is a local problem, never the release's fault: the import is blocked,
// the download stays complete in its client and a retry imports it once the
// cause is fixed.
const (
	CodeNoSpace       = "no-space"       // the file system is full, or the copy would break the reserve
	CodeConflict      = "conflict"       // a file lootarr does not own is in the way
	CodePermission    = "permission"     // lootarr may not read the payload or write the library (or it is read-only)
	CodePathNotFound  = "path-not-found" // the payload is gone
	CodeRecycleFailed = "recycle-failed" // the file at the destination could not be recycled first
	CodeRecordFailed  = "record-failed"  // the file is in place but the library record was not written
	CodePlaceFailed   = "place-failed"   // any other error while placing the file
)

// errRecord marks an error writing the library record of a placed file.
var errRecord = errors.New("the library record was not written")

// recordError marks err as a failed library write, keeping its cause.
func recordError(err error) error { return fmt.Errorf("%w: %w", errRecord, err) }

// errNotRecycled says the recycling rule did not move the file (dry-run,
// off, or the file changed under it).
var errNotRecycled = errors.New("the recycling rule did not move the file")

// placeCodes map the errors of a placement to their reason code, first match wins.
var placeCodes = []struct {
	code string
	errs []error
}{
	{CodeNoSpace, []error{ErrNoSpace, syscall.ENOSPC, syscall.EDQUOT}},
	{CodeConflict, []error{errConflict}},
	{CodePermission, []error{fs.ErrPermission, syscall.EROFS}}, // fs.ErrPermission matches EACCES and EPERM
	{CodePathNotFound, []error{fs.ErrNotExist}},
	{CodeRecycleFailed, []error{errNotRecycled}},
	{CodeRecordFailed, []error{errRecord}},
}

// placeCode names what went wrong placing a file (pure).
func placeCode(err error) string {
	for _, c := range placeCodes {
		for _, target := range c.errs {
			if errors.Is(err, target) {
				return c.code
			}
		}
	}
	return CodePlaceFailed
}

// rootProblem reports a code the root folder's own check can see (free
// space, writable), so its health is refreshed at once.
func rootProblem(code string) bool { return code == CodeNoSpace || code == CodePermission }

// placeFailure blocks an import whose file could not be placed; a problem of
// the root folder is told to its check.
func (s *Service) placeFailure(root string, id int64, items []domain.EventItem, err error) result {
	code := placeCode(err)
	if rootProblem(code) && s.d.RootProblem != nil {
		s.d.RootProblem(root)
	}
	return blocked(id, code, items, err.Error())
}
