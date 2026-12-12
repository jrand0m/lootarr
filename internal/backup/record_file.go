// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// RecordFile holds the restore record beside the database.
const RecordFile = "restore.json"

// ReadRecord reads the restore record of dir; false when there is none.
func ReadRecord(dir string) (Record, bool, error) {
	b, err := os.ReadFile(filepath.Join(dir, RecordFile))
	if errors.Is(err, os.ErrNotExist) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	var r Record
	if err := json.Unmarshal(b, &r); err != nil {
		return Record{}, false, err
	}
	return r, true, nil
}

// WriteRecord replaces the restore record through a temporary file, so a
// crash leaves the old or the new one.
func WriteRecord(dir string, r Record) error {
	b, _ := json.MarshalIndent(r, "", "  ") // plain fields always encode
	path := filepath.Join(dir, RecordFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// RemoveRecord deletes the restore record.
func RemoveRecord(dir string) error {
	return os.Remove(filepath.Join(dir, RecordFile))
}
