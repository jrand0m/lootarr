// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"encoding/json"
	"fmt"
)

// Writer issues this node's local changes as deltas under the origin of its
// store. Counters continue from that origin's streams in its seen vector, and
// every delta gets the next counter of its (origin, kind) stream and a fresh
// stamp. The caller merges
// each delta into its own state like a received one. One goroutine owns a
// Writer.
type Writer struct {
	origin string
	mode   Mode
	clock  *Clock
	last   VersionVector
}

// NewWriter resumes the streams of origin from the seen vector.
func NewWriter(origin string, mode Mode, clock *Clock, seen VersionVector) *Writer {
	last := VersionVector{}
	for s, n := range seen {
		if s.Origin == origin {
			last[s] = n
		}
	}
	return &Writer{origin: origin, mode: mode, clock: clock, last: last}
}

// Mode is the membership mode the writer issues changes for.
func (w *Writer) Mode() Mode { return w.mode }

// Add makes key present with a new add tag (the delta's own dot).
func (w *Writer) Add(key ItemKey) Delta {
	return w.issue(key, func(it Item, d Dot, at HLC) { it.Adds[d] = at })
}

// Remove removes the add tags this node had observed for key (the tags it
// had applied to its library, never the document's current tags), so a
// concurrent add it never saw keeps the item present. Grow-only mode, and a
// removal with nothing observed, produce no delta.
func (w *Writer) Remove(key ItemKey, observed []Dot) (Delta, bool) {
	if w.mode == GrowOnly || len(observed) == 0 {
		return Delta{}, false
	}
	return w.issue(key, func(it Item, _ Dot, _ HLC) {
		for _, d := range observed {
			it.Removed[d] = struct{}{}
		}
	}), true
}

// Set writes a settings field of key.
func (w *Writer) Set(key ItemKey, field string, value json.RawMessage) (Delta, error) {
	if !fieldPattern.MatchString(field) {
		return Delta{}, fmt.Errorf("malformed field name %q", field)
	}
	return w.register(key, value, func(it Item, r Register) { it.Fields[field] = r })
}

// PutHint publishes the hint for a unit of key; trackers lists the public
// trackers its magnet may name.
func (w *Writer) PutHint(key ItemKey, unit string, h Hint, trackers Trackers) (Delta, error) {
	hk, err := ParseHintKey(unit, h.Quality)
	if err != nil {
		return Delta{}, err
	}
	if err := h.Check(trackers); err != nil {
		return Delta{}, err
	}
	value, _ := json.Marshal(h)
	return w.register(key, value, func(it Item, r Register) { it.Hints[hk] = r })
}

// register checks value before any counter is used, then issues the delta
// that stores it.
func (w *Writer) register(key ItemKey, value json.RawMessage, put func(Item, Register)) (Delta, error) {
	v, err := compactJSON(value)
	if err != nil {
		return Delta{}, err
	}
	return w.issue(key, func(it Item, _ Dot, at HLC) { put(it, Register{Value: v, Stamp: at}) }), nil
}

func (w *Writer) issue(key ItemKey, fill func(it Item, d Dot, at HLC)) Delta {
	s := Stream{Origin: w.origin, Kind: key.Kind()}
	w.last[s]++
	d := Delta{Dot: Dot{Stream: s, Counter: w.last[s]}, Stamp: w.clock.Tick(), Item: NewItem(key)}
	fill(d.Item, d.Dot, d.Stamp)
	return d
}
