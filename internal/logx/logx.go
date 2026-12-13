// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package logx holds the logging steps the services share.
package logx

import "log/slog"

// WarnIf logs a failed step that does not stop the work: msg names the
// step, args add context and err is appended as "err". A nil err logs
// nothing.
func WarnIf(log *slog.Logger, msg string, err error, args ...any) {
	if err != nil {
		log.Warn(msg, append(args, "err", err)...)
	}
}
