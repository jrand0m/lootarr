// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"crypto/subtle"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HeaderNode carries the calling node's id on every peer request.
const HeaderNode = "X-Lootarr-Node"

// Inbound limit per peer.
const (
	ratePerSecond = 10
	burst         = 20
)

// authenticate returns the configured peer a request comes from: its node
// header names a configured peer and its bearer token matches that peer's
// token (compared in constant time).
func (s *Service) authenticate(r *http.Request) (string, bool) {
	node := r.Header.Get(HeaderNode)
	p, ok := s.d.Config().Peers[node]
	want := p.Token.Value()
	got, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || want == "" || !bearer {
		return "", false
	}
	return node, subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// limiter keeps one token bucket per peer.
type limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	at     time.Time
}

// allow takes a token from peer's bucket; when there is none it returns
// how long until the next one.
func (l *limiter) allow(peer string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buckets == nil {
		l.buckets = map[string]*bucket{}
	}
	b, ok := l.buckets[peer]
	if !ok {
		b = &bucket{tokens: burst, at: now}
		l.buckets[peer] = b
	}
	b.tokens = math.Min(burst, b.tokens+now.Sub(b.at).Seconds()*ratePerSecond)
	b.at = now
	if b.tokens < 1 {
		return false, time.Duration((1 - b.tokens) / ratePerSecond * float64(time.Second))
	}
	b.tokens--
	return true, 0
}

// retryAfter is the Retry-After value: whole seconds, at least one.
func retryAfter(d time.Duration) string {
	return strconv.Itoa(max(1, int(math.Ceil(d.Seconds()))))
}

// peerRoute authenticates and rate-limits a peer request before fn.
func (s *Service) peerRoute(fn func(w http.ResponseWriter, r *http.Request, peer string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		peer, ok := s.authenticate(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if ok, wait := s.limit.allow(peer, s.clock.Now()); !ok {
			w.Header().Set("Retry-After", retryAfter(wait))
			writeError(w, apiError{http.StatusTooManyRequests, "rate_limited", "too many requests"})
			return
		}
		fn(w, r, peer)
	}
}
