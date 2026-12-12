// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rules

import (
	"io"
	"log/slog"
)

// discard is the logger of a runner nobody gave one.
var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

// WithLog makes the runner log every run, action and undo; nil keeps it quiet.
func (r *Runner) WithLog(l *slog.Logger) *Runner {
	if l != nil {
		r.log = l
	}
	return r
}
