// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import (
	"testing"
	"time"
)

func TestBackupEventsGoToHistoryAndTheStream(t *testing.T) {
	for _, typ := range []EventType{EvBackupCompleted, EvBackupFailed, EvBackupRemoved, EvBackupRestored, EvBackupRestoreFailed} {
		if !typ.Known() || !typ.Persisted() || !typ.Streamed() {
			t.Errorf("%s: known %v history %v stream %v", typ, typ.Known(), typ.Persisted(), typ.Streamed())
		}
	}
	if string(EvBackupRestoreFailed) != "backup.restore_failed" || string(EvBackupCompleted) != "backup.completed" {
		t.Fatal("backup event names")
	}
}

func TestBackupPayloadsJSON(t *testing.T) {
	got := jsonOf(t, BackupEventData{File: "a.tar.gz", SizeBytes: 10, Kind: "manual", Reason: "manual", DurationMs: 5})
	if got != `{"file":"a.tar.gz","sizeBytes":10,"kind":"manual","reason":"manual","durationMs":5}` {
		t.Fatal(got)
	}
	got = jsonOf(t, BackupEventData{Kind: "scheduled", Reason: "scheduled", Error: "disk full"})
	if got != `{"kind":"scheduled","reason":"scheduled","error":"disk full"}` {
		t.Fatal(got)
	}
	got = jsonOf(t, RestoreEventData{Archive: "a", BeforeArchive: "b", FromVersion: "0.17.0", SchemaVersion: 430, RequestedBy: "user"})
	if got != `{"archive":"a","beforeArchive":"b","fromVersion":"0.17.0","schemaVersion":430,"requestedBy":"user"}` {
		t.Fatal(got)
	}
}

func TestCommandStateJSON(t *testing.T) {
	at := time.Date(2026, 12, 8, 3, 15, 0, 0, time.UTC)
	got := jsonOf(t, CommandState{ID: "x", Name: "backup", State: CommandRunning, Progress: 42, Message: "Copying the database", StartedAt: at})
	if got != `{"id":"x","name":"backup","state":"running","progress":42,"message":"Copying the database","startedAt":"2026-12-08T03:15:00Z"}` {
		t.Fatal(got)
	}
	done := CommandState{ID: "x", Name: "backup", State: CommandCompleted, Progress: 100, StartedAt: at, FinishedAt: &at, Result: map[string]any{"file": "a"}}
	if got := jsonOf(t, done); got != `{"id":"x","name":"backup","state":"completed","progress":100,"startedAt":"2026-12-08T03:15:00Z","finishedAt":"2026-12-08T03:15:00Z","result":{"file":"a"}}` {
		t.Fatal(got)
	}
	if !done.Finished() || (CommandState{State: CommandRunning}).Finished() || !(CommandState{State: CommandFailed}).Finished() {
		t.Fatal("finished")
	}
}
