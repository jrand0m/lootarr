// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package backup writes, lists, keeps and restores backup archives: one
// tar.gz with a consistent copy of the database and the secret key.
package backup

import "time"

// Kind says why a backup exists.
type Kind string

const (
	Scheduled    Kind = "scheduled"     // written by the schedule; the only kind retention removes
	Manual       Kind = "manual"        // asked for in the web UI or on the command line
	PreRestore   Kind = "pre-restore"   // the state a restore replaced
	PreMigration Kind = "pre-migration" // a single database file written before a schema migration
)

// Restorable reports whether archives of this kind can be restored: only
// the tar.gz kinds carry the secret key.
func (k Kind) Restorable() bool { return k != PreMigration }

// Archive is one backup in the backups folder.
type Archive struct {
	Name           string    `json:"name"`
	Kind           Kind      `json:"kind"`
	CreatedAt      time.Time `json:"createdAt"`
	SizeBytes      int64     `json:"sizeBytes"`
	LootarrVersion string    `json:"lootarrVersion,omitempty"`
	SchemaVersion  int       `json:"schemaVersion,omitempty"`
	Restorable     bool      `json:"restorable"`
	PendingRestore bool      `json:"pendingRestore"`
}
