// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// FormatVersion is the archive layout this lootarr writes and reads.
const FormatVersion = 1

// Who asked for a backup.
const (
	BySchedule = "schedule"
	ByUser     = "user"
	ByCLI      = "cli"
	ByRestore  = "restore"
)

// Manifest is the first member of an archive and describes the rest.
type Manifest struct {
	Format         int       `json:"format"`
	Kind           Kind      `json:"kind"`
	CreatedAt      time.Time `json:"createdAt"`
	LootarrVersion string    `json:"lootarrVersion"`
	SchemaVersion  int       `json:"schemaVersion"`
	DBBytes        int64     `json:"dbBytes"`
	DBSha256       string    `json:"dbSha256"`
	RequestedBy    string    `json:"requestedBy"`
}

// Validate checks what a restore relies on.
func (m Manifest) Validate() error {
	if m.Format != FormatVersion {
		return fmt.Errorf("archive format %d is not one this lootarr reads", m.Format)
	}
	if b, err := hex.DecodeString(m.DBSha256); err != nil || len(b) != 32 {
		return errors.New("archive manifest has no valid database checksum")
	}
	if m.Kind != Scheduled && m.Kind != Manual && m.Kind != PreRestore {
		return fmt.Errorf("archive kind %q is unknown", m.Kind)
	}
	return nil
}

// ParseManifest reads and validates a manifest.
func ParseManifest(b []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("archive manifest is unreadable: %w", err)
	}
	return m, m.Validate()
}
