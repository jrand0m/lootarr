// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"fmt"
	"strings"
	"time"
)

// Log is the log section: level, recent lines kept in memory and the
// rotating log file.
type Log struct {
	Level       string
	RecentLines int
	FileSize    int64
	Files       int
}

// Backups is data.backups: how often an archive is written and how many
// scheduled ones are kept.
type Backups struct {
	Interval time.Duration
	Keep     int
}

func logFields() []Field {
	return []Field{
		{Name: "recentLines", Node: &Node{Kind: KindInt, Default: "10000", Check: between(1000, 50000),
			Doc: "How many recent log lines lootarr keeps in memory for System › Logs; they also stay within 4 MiB, oldest first out."}},
		{Name: "fileSize", Node: &Node{Kind: KindString, Default: "10MiB", Check: checkLogFileSize,
			Doc: "Size at which the log file in the logs folder of the data folder starts a new file, with a unit such as 10MiB."}},
		{Name: "files", Node: &Node{Kind: KindInt, Default: "3", Check: between(0, 20),
			Doc: "How many log files are kept, the current one included; 0 writes no log file (lines still go to the console and System › Logs)."}},
	}
}

func backupsNode() *Node {
	return obj("Backup archives of the database and the secret key.",
		Field{Name: "interval", Node: &Node{Kind: KindDuration, Default: "168h", Check: checkBackupInterval,
			Doc: "How often lootarr writes a backup archive of the database and the secret key to the backups folder; 0 turns scheduled backups off."}},
		Field{Name: "keep", Node: &Node{Kind: KindInt, Default: "4", Check: between(1, 100),
			Doc: "How many scheduled backups are kept; older scheduled ones are removed. Backups made by hand or before a restore or migration stay until you delete them."}},
	)
}

// checkLogFileSize wants a size with a unit from 1 MiB to 1 GiB.
func checkLogFileSize(s string) error {
	n, err := ParseSize(s)
	if err != nil || !strings.ContainsFunc(s, func(r rune) bool { return r >= 'A' }) {
		return fmt.Errorf("must be a size with a unit such as 10MiB")
	}
	if n < 1<<20 || n > 1<<30 {
		return fmt.Errorf("must be from 1MiB to 1GiB")
	}
	return nil
}

// checkBackupInterval allows 0 (off) or at least an hour.
func checkBackupInterval(s string) error {
	if d, err := time.ParseDuration(s); err == nil && d != 0 && d < time.Hour {
		return fmt.Errorf("must be 0 or at least 1h")
	}
	return nil
}

func logOf(t tree) Log {
	l, _ := t["log"].(tree)
	size, _ := ParseSize(strOf(l["fileSize"])) // validated by the schema
	return Log{Level: strOf(l["level"]), RecentLines: intOf(l["recentLines"]), FileSize: size, Files: intOf(l["files"])}
}

func backupsOf(t tree) Backups {
	b, _ := t["data"].(tree)["backups"].(tree)
	return Backups{Interval: durOf(b["interval"]), Keep: intOf(b["keep"])}
}
