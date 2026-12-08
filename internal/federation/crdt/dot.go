// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Stream is one counter sequence: the changes one origin made to items of
// one media kind.
type Stream struct {
	Origin string
	Kind   domain.MediaKind
}

// An origin is a node id and the incarnation of that node's store,
// "node~incarnation". A node that loses its store comes back as a new
// incarnation, so its new changes never reuse the dots of its earlier ones.
// A store first enabled before incarnations existed writes under the bare
// node id. Dots, vectors, floors and the change log use the whole origin;
// everything that asks which node wrote a change uses NodeOf.

// incarnationMark separates the node id from the incarnation in an origin.
const incarnationMark = "~"

// originPattern is the grammar of origins.
var originPattern = regexp.MustCompile(`^` + nodeGrammar + `(` + incarnationMark + `[a-z0-9]+)?$`)

// OriginOf is the origin of node's store incarnation ("" for a store
// enabled before incarnations existed).
func OriginOf(node, incarnation string) string {
	if incarnation == "" {
		return node
	}
	return node + incarnationMark + incarnation
}

// NodeOf is the node id of an origin.
func NodeOf(origin string) string {
	node, _, _ := strings.Cut(origin, incarnationMark)
	return node
}

// Node is the id of the node that writes the stream.
func (s Stream) Node() string { return NodeOf(s.Origin) }

func (s Stream) String() string { return s.Origin + "/" + string(s.Kind) }

// ParseStream reads the text form "origin/kind".
func ParseStream(text string) (Stream, error) {
	origin, kind, ok := strings.Cut(text, "/")
	s := Stream{Origin: origin, Kind: domain.MediaKind(kind)}
	if !ok || s.check() != nil {
		return Stream{}, fmt.Errorf("malformed stream %q", text)
	}
	return s, nil
}

func (s Stream) check() error {
	if !originPattern.MatchString(s.Origin) {
		return fmt.Errorf("malformed origin %q", s.Origin)
	}
	if _, ok := keyForms[s.Kind]; !ok {
		return fmt.Errorf("media kind %q is not replicated", s.Kind)
	}
	return nil
}

// MarshalText writes the text form, so a stream is a JSON object key.
func (s Stream) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalText parses the text form.
func (s *Stream) UnmarshalText(b []byte) error {
	v, err := ParseStream(string(b))
	*s = v
	return err
}

// Dot tags one change: its stream and its counter there (from 1).
type Dot struct {
	Stream  Stream
	Counter uint64
}

// Compare orders by stream text, then counter.
func (d Dot) Compare(o Dot) int {
	return cmp.Or(cmp.Compare(d.Stream.String(), o.Stream.String()), cmp.Compare(d.Counter, o.Counter))
}

type dotJSON struct {
	Origin  string           `json:"origin"`
	Kind    domain.MediaKind `json:"kind"`
	Counter uint64           `json:"counter"`
}

// MarshalJSON writes {"origin","kind","counter"}.
func (d Dot) MarshalJSON() ([]byte, error) {
	return json.Marshal(dotJSON{Origin: d.Stream.Origin, Kind: d.Stream.Kind, Counter: d.Counter})
}

// UnmarshalJSON parses and checks a dot.
func (d *Dot) UnmarshalJSON(b []byte) error {
	var j dotJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}
	s := Stream{Origin: j.Origin, Kind: j.Kind}
	if err := s.check(); err != nil {
		return err
	}
	if j.Counter == 0 {
		return fmt.Errorf("dot %s has no counter", s)
	}
	*d = Dot{Stream: s, Counter: j.Counter}
	return nil
}

// VersionVector holds, per stream, the highest counter up to which every
// change has been seen (no gaps below it).
type VersionVector map[Stream]uint64

// Covers reports whether the change tagged d has been seen.
func (v VersionVector) Covers(d Dot) bool { return v[d.Stream] >= d.Counter }

// Advance moves stream s forward over every next counter that held reports,
// stopping at the first gap; it reports whether the vector moved. Changes
// that arrive out of order are held elsewhere until the gap fills.
func (v VersionVector) Advance(s Stream, held func(counter uint64) bool) bool {
	start := v[s]
	for held(v[s] + 1) {
		v[s]++
	}
	return v[s] != start
}

// Join is the per-stream maximum of v and o, as a new vector.
func (v VersionVector) Join(o VersionVector) VersionVector {
	out := v.Clone()
	for s, n := range o {
		out[s] = max(out[s], n)
	}
	return out
}

// Clone copies v.
func (v VersionVector) Clone() VersionVector {
	out := make(VersionVector, len(v))
	for s, n := range v {
		out[s] = n
	}
	return out
}

// Only keeps the streams of the given kinds, as a new vector.
func (v VersionVector) Only(kinds ...domain.MediaKind) VersionVector {
	out := VersionVector{}
	for s, n := range v {
		if slices.Contains(kinds, s.Kind) {
			out[s] = n
		}
	}
	return out
}

// Meet is the per-stream minimum of all vectors: what every one of them has
// seen. A stream missing from any vector is left out.
func Meet(vs ...VersionVector) VersionVector {
	out := VersionVector{}
	if len(vs) == 0 {
		return out
	}
	for s, n := range vs[0] {
		for _, o := range vs {
			n = min(n, o[s])
		}
		if n > 0 {
			out[s] = n
		}
	}
	return out
}

// Span is the run of counters (After, Upto] of one stream.
type Span struct {
	Stream      Stream
	After, Upto uint64
}

// Missing lists, per stream in stream order, the counters v has seen and
// other has not.
func (v VersionVector) Missing(other VersionVector) []Span {
	var out []Span
	for s, n := range v {
		if n > other[s] {
			out = append(out, Span{Stream: s, After: other[s], Upto: n})
		}
	}
	slices.SortFunc(out, func(a, b Span) int { return cmp.Compare(a.Stream.String(), b.Stream.String()) })
	return out
}
