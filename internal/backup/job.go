// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"context"
	"errors"
)

// JobName is the scheduled backup job.
const JobName = "backups.scheduled"

// Scheduled is the job: it writes a scheduled archive, then removes the
// scheduled ones beyond the newest Keep. A backup already running skips the
// run; a failure is returned so the scheduler backs off.
func (s *Service) Scheduled(ctx context.Context) error {
	_, err := s.Run(ctx, Scheduled, BySchedule)
	if errors.Is(err, ErrRunning) {
		s.o.Log.Info("scheduled backup skipped: a backup is running")
		return nil
	}
	if err != nil {
		return err
	}
	return s.retain(ctx)
}

// retain removes what retention says from the folder as it is now, so it
// ends in the same state however often it runs.
func (s *Service) retain(ctx context.Context) error {
	list, err := s.List(ctx)
	if err != nil {
		return err
	}
	for _, a := range Remove(list, s.o.Keep) {
		n, _ := Parse(a.Name) // listed names parse
		if err := s.remove(n, "retention", BySchedule); err != nil {
			return err
		}
		s.o.Log.Info("backup removed by retention", "file", a.Name, "keep", s.o.Keep)
	}
	return nil
}
