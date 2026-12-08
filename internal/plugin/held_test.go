// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package plugin

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"
)

// heldErr is a transport error saying the service asked to wait, like the
// shared client's.
type heldErr struct{ until time.Time }

func (e heldErr) Error() string        { return "rate limited: wait until " + e.until.String() }
func (e heldErr) HeldUntil() time.Time { return e.until }

type failingDoer struct{ err error }

func (d failingDoer) Do(*http.Request) (*http.Response, error) { return nil, d.err }

func TestAHeldServiceIsRateLimitedNotUnreachable(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	until := now.Add(40 * time.Minute)
	err := fmt.Errorf("get: %w", heldErr{until})
	if got := ClassifyTransport(err); got != ClassRateLimited {
		t.Fatalf("class %q", got)
	}
	if got := RetryAt(err, now); got == nil || !got.Equal(until) {
		t.Fatalf("retry at %v", got)
	}
	_, ferr := Fetch(failingDoer{err}, get(t, "https://x.test/?apikey=s"), 10)
	if ClassOf(ferr) != ClassRateLimited {
		t.Fatalf("fetch: %v", ferr)
	}
	if got := RetryAt(ferr, now); got == nil || !got.Equal(until) {
		t.Fatalf("fetch keeps the wait: %v", got)
	}
}

func TestRetryAtFromAnAnnouncedWait(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	e := Errorf(ClassRateLimited, "slow down")
	e.RetryAfter = 5 * time.Minute
	if got := RetryAt(e, now); got == nil || !got.Equal(now.Add(5*time.Minute)) {
		t.Fatalf("%v", got)
	}
	e.RetryAfter = time.Nanosecond
	if got := RetryAt(e, now); got == nil || !got.Equal(now.Add(time.Nanosecond)) {
		t.Fatalf("the smallest wait counts: %v", got)
	}
	if got := RetryAt(Errorf(ClassRateLimited, "no wait given"), now); got != nil {
		t.Fatalf("no announced wait: %v", got)
	}
	if got := RetryAt(errors.New("dial"), now); got != nil {
		t.Fatalf("plain error: %v", got)
	}
}

func TestClassifyTransportTimeouts(t *testing.T) {
	if got := ClassifyTransport(context.DeadlineExceeded); got != ClassTimeout {
		t.Errorf("deadline: %q", got)
	}
	if got := ClassifyTransport(&net.DNSError{Err: "slow", Name: "x.test", IsTimeout: true}); got != ClassTimeout {
		t.Errorf("a transport timeout that is not a deadline: %q", got)
	}
	if got := ClassifyTransport(&net.DNSError{Err: "no such host", Name: "x.test"}); got != ClassUnreachable {
		t.Errorf("not found: %q", got)
	}
}

func TestClassOr(t *testing.T) {
	if got := ClassOr(Errorf(ClassParse, "x"), ClassUnreachable); got != ClassParse {
		t.Errorf("classified: %q", got)
	}
	if got := ClassOr(heldErr{time.Now()}, ClassUnreachable); got != ClassRateLimited {
		t.Errorf("held: %q", got)
	}
	if got := ClassOr(errors.New("x"), ClassConfig); got != ClassConfig {
		t.Errorf("default: %q", got)
	}
}

func TestKeptBackOnlyForRequestsNeverSent(t *testing.T) {
	if !KeptBack(Wrap(ClassRateLimited, "request failed", heldErr{time.Now()})) {
		t.Fatal("a held request was sent")
	}
	if KeptBack(Errorf(ClassRateLimited, "429 Too Many Requests")) || KeptBack(nil) {
		t.Fatal("a throttle the service answered counts as kept back")
	}
}
