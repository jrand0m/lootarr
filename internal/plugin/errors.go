// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package plugin

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"
)

// FailureClass is an IntegrationHealth failure class.
type FailureClass string

const (
	ClassAuth        FailureClass = "auth"
	ClassRateLimited FailureClass = "rate_limited"
	ClassTimeout     FailureClass = "timeout"
	ClassUnreachable FailureClass = "unreachable"
	ClassParse       FailureClass = "parse"
	ClassServerError FailureClass = "server_error"
	ClassConfig      FailureClass = "config"
	ClassPath        FailureClass = "path"
	// ClassIdentityMismatch: the server at the pinned address is not the one that was paired.
	ClassIdentityMismatch FailureClass = "identity_mismatch"
)

// ErrNotFound is returned (wrapped) when a lookup target does not exist; it is
// a normal outcome, not a health failure.
var ErrNotFound = errors.New("not found")

// ErrUnsupported is returned (wrapped) when a client cannot perform an
// operation at all; it is a normal outcome, not a health failure.
var ErrUnsupported = errors.New("not supported by this client")

// Error is a plugin failure carrying the class health reporting needs.
type Error struct {
	Class FailureClass
	Msg   string
	Err   error
	// RetryAfter is how long the remote service asked to wait (rate limited).
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Class, e.Msg, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Class, e.Msg)
}

func (e *Error) Unwrap() error { return e.Err }

// Errorf builds a classified error.
func Errorf(class FailureClass, format string, args ...any) *Error {
	return &Error{Class: class, Msg: fmt.Sprintf(format, args...)}
}

// Wrap classifies an underlying error.
func Wrap(class FailureClass, msg string, err error) *Error {
	return &Error{Class: class, Msg: msg, Err: err}
}

// asError finds the plugin error in err's chain; the zero Error when none.
func asError(err error) Error {
	var pe *Error
	if errors.As(err, &pe) {
		return *pe
	}
	return Error{}
}

// RetryAfterOf is the wait a rate-limited plugin error asked for (0 = none).
func RetryAfterOf(err error) time.Duration { return asError(err).RetryAfter }

// ClassOf returns the failure class of err, or "" when it is not a plugin error.
func ClassOf(err error) FailureClass { return asError(err).Class }

// held is a transport error saying the service asked lootarr to wait until a
// time before asking again; the request was never sent.
type held interface{ HeldUntil() time.Time }

func heldUntil(err error) (time.Time, bool) {
	var h held
	if errors.As(err, &h) {
		return h.HeldUntil(), true
	}
	return time.Time{}, false
}

// KeptBack reports a request lootarr never sent because it was waiting out
// a rate limit (the service said nothing about it this time).
func KeptBack(err error) bool {
	_, ok := heldUntil(err)
	return ok
}

// RetryAt is when a rate-limited service may be asked again: the time it
// asked lootarr to wait until, else now plus the wait a plugin error
// carries; nil when the error names no wait.
func RetryAt(err error, now time.Time) *time.Time {
	if until, ok := heldUntil(err); ok {
		return &until
	}
	if d := RetryAfterOf(err); d > 0 {
		at := now.Add(d)
		return &at
	}
	return nil
}

// ClassOr is err's failure class: its plugin class, rate limited for a
// service lootarr is waiting out, else def.
func ClassOr(err error, def FailureClass) FailureClass {
	if c := ClassOf(err); c != "" {
		return c
	}
	if _, ok := heldUntil(err); ok {
		return ClassRateLimited
	}
	return def
}

// ClassifyTransport maps a transport-level error to rate limited (a wait
// the service asked for), timeout or unreachable.
func ClassifyTransport(err error) FailureClass {
	if _, ok := heldUntil(err); ok {
		return ClassRateLimited
	}
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return ClassTimeout
	}
	return ClassUnreachable
}

// ClassifyStatus maps an HTTP status to a failure class ("" = not a failure
// at this level; 404 and friends are the caller's to interpret).
func ClassifyStatus(status int) FailureClass {
	switch {
	case status == 401 || status == 403:
		return ClassAuth
	case status == 429:
		return ClassRateLimited
	case status >= 500:
		return ClassServerError
	}
	return ""
}
