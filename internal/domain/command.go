// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import "time"

// CommandStatus is where a long-running command started by a person is.
type CommandStatus string

const (
	CommandRunning   CommandStatus = "running"
	CommandCompleted CommandStatus = "completed"
	CommandFailed    CommandStatus = "failed"
)

// CommandState is the progress of a command, carried by command.updated.
// Progress stays below 100 until the command has completed.
type CommandState struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	State      CommandStatus `json:"state"`
	Progress   int           `json:"progress"`
	Message    string        `json:"message,omitempty"`
	StartedAt  time.Time     `json:"startedAt"`
	FinishedAt *time.Time    `json:"finishedAt,omitempty"`
	Result     any           `json:"result,omitempty"`
}

// Finished reports whether the command has ended, well or not.
func (c CommandState) Finished() bool { return c.State != CommandRunning }
