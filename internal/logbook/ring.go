// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import "slices"

// RecentBytes caps the memory the recent lines may account for.
const RecentBytes = 4 << 20

// ring holds the most recent lines, bounded by count and by accounted bytes;
// it grows on demand and drops the oldest first. Its one writer is the
// handler, under the book's lock.
type ring struct {
	buf      []*Line
	start    int // index of the oldest line in buf
	maxLines int
	maxBytes int
	bytes    int
	seq      uint64 // of the newest line
}

func newRing(lines, bytes int) *ring { return &ring{maxLines: lines, maxBytes: bytes} }

// append numbers the line and adds it, evicting the oldest while a bound is
// passed (the newest line always stays).
func (r *ring) append(l *Line) {
	r.seq++
	l.Seq = r.seq
	r.buf = append(r.buf, l)
	r.bytes += Cost(l)
	for r.len() > 1 && (r.len() > r.maxLines || r.bytes > r.maxBytes) {
		r.bytes -= Cost(r.buf[r.start])
		r.buf[r.start] = nil
		r.start++
	}
	if r.start > len(r.buf)/2 {
		n := copy(r.buf, r.buf[r.start:])
		clear(r.buf[n:])
		r.buf, r.start = r.buf[:n], 0
	}
}

func (r *ring) len() int { return len(r.buf) - r.start }

// read returns the newest f.Limit matching lines after f.Since, oldest first;
// dropped counts lines after f.Since that are gone; next is the newest
// sequence number.
func (r *ring) read(f Filter) (lines []*Line, dropped, next uint64) {
	kept := r.buf[r.start:]
	gone := r.seq - uint64(len(kept)) // the newest line no longer kept
	dropped = gone - min(gone, f.Since)
	for i := len(kept) - 1; i >= 0 && kept[i].Seq > f.Since && (f.Limit == 0 || len(lines) < f.Limit); i-- {
		if f.Match(kept[i]) {
			lines = append(lines, kept[i])
		}
	}
	slices.Reverse(lines)
	return lines, dropped, r.seq
}
