// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"strconv"
)

// HLC is a hybrid logical clock stamp: wall time in unix milliseconds, a
// logical counter for events within one millisecond, and the node that issued
// it as the final tie-breaker. Stamps are totally ordered.
type HLC struct {
	Wall    int64
	Logical uint32
	Node    string
}

// nodeGrammar is the grammar of node ids.
const nodeGrammar = `[a-z][a-z0-9]*`

// hlcPattern is the text form: 13 wall digits, 10 logical digits, the node.
var hlcPattern = regexp.MustCompile(`^([0-9]{13})\.([0-9]{10})\.(` + nodeGrammar + `)$`)

// Compare orders by wall time, then logical counter, then node id.
func (h HLC) Compare(o HLC) int {
	return cmp.Or(cmp.Compare(h.Wall, o.Wall), cmp.Compare(h.Logical, o.Logical), cmp.Compare(h.Node, o.Node))
}

// IsZero reports whether h was never set.
func (h HLC) IsZero() bool { return h == HLC{} }

// String is the fixed-width text form; byte order of two strings matches
// Compare, so stored stamps sort correctly as text.
func (h HLC) String() string { return fmt.Sprintf("%013d.%010d.%s", h.Wall, h.Logical, h.Node) }

// ParseHLC reads the text form written by String.
func ParseHLC(s string) (HLC, error) {
	m := hlcPattern.FindStringSubmatch(s)
	if m == nil {
		return HLC{}, fmt.Errorf("malformed clock stamp %q", s)
	}
	wall, _ := strconv.ParseInt(m[1], 10, 64)
	logical, err := strconv.ParseUint(m[2], 10, 32)
	if err != nil {
		return HLC{}, fmt.Errorf("clock stamp %q: logical counter out of range", s)
	}
	return HLC{Wall: wall, Logical: uint32(logical), Node: m[3]}, nil
}

// MarshalText writes the text form, so a stamp is a JSON string.
func (h HLC) MarshalText() ([]byte, error) { return []byte(h.String()), nil }

// UnmarshalText parses the text form.
func (h *HLC) UnmarshalText(b []byte) error {
	v, err := ParseHLC(string(b))
	*h = v
	return err
}

// Clock issues stamps for one node. Stamps never go backwards, even when the
// wall clock steps back or the node restarts with the last stamp it issued.
// One goroutine owns a Clock.
type Clock struct {
	node string
	last HLC
	now  func() int64
}

// NewClock resumes after last (the zero stamp on first start); now returns
// the wall time in unix milliseconds.
func NewClock(node string, last HLC, now func() int64) *Clock {
	return &Clock{node: node, last: last, now: now}
}

// Last is the most recent stamp issued.
func (c *Clock) Last() HLC { return c.last }

// Tick issues a stamp for a local event.
func (c *Clock) Tick() HLC { return c.step(HLC{}) }

// Observe moves the clock past a stamp received from another node and issues
// the stamp of the receive event.
func (c *Clock) Observe(remote HLC) HLC { return c.step(remote) }

func (c *Clock) step(remote HLC) HLC {
	wall := max(c.now(), c.last.Wall, remote.Wall)
	next := int64(-1)
	for _, h := range []HLC{c.last, remote} {
		if h.Wall == wall && !h.IsZero() {
			next = max(next, int64(h.Logical))
		}
	}
	c.last = c.at(wall, next+1)
	return c.last
}

// at builds the stamp for wall and logical, moving to the next millisecond
// when the logical counter would overflow.
func (c *Clock) at(wall, logical int64) HLC {
	if logical > math.MaxUint32 {
		return HLC{Wall: wall + 1, Node: c.node}
	}
	return HLC{Wall: wall, Logical: uint32(logical), Node: c.node}
}
