// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
)

// Register is a last-writer-wins value: the greater stamp wins.
type Register struct {
	Value json.RawMessage
	Stamp HLC
}

// NewRegister checks value is JSON and stores it compacted, so equal values
// are equal bytes on every node.
func NewRegister(value json.RawMessage, stamp HLC) (Register, error) {
	v, err := compactJSON(value)
	if err != nil {
		return Register{}, err
	}
	if stamp.IsZero() {
		return Register{}, errors.New("register without a stamp")
	}
	return Register{Value: v, Stamp: stamp}, nil
}

func compactJSON(value json.RawMessage) (json.RawMessage, error) {
	var buf bytes.Buffer
	if err := json.Compact(&buf, value); err != nil {
		return nil, fmt.Errorf("register value: %w", err)
	}
	return buf.Bytes(), nil
}

// Join keeps the register with the greater stamp; equal stamps (which one
// change never produces twice with different values) fall back to the
// greater value so the result is the same on every node.
func (r Register) Join(o Register) Register {
	if c := cmp.Or(r.Stamp.Compare(o.Stamp), bytes.Compare(r.Value, o.Value)); c < 0 {
		return o
	}
	return r
}

type registerJSON struct {
	Value json.RawMessage `json:"v"`
	Stamp HLC             `json:"s"`
}

// MarshalJSON writes {"v": value, "s": stamp}.
func (r Register) MarshalJSON() ([]byte, error) { return json.Marshal(registerJSON(r)) }

// UnmarshalJSON parses and checks a register.
func (r *Register) UnmarshalJSON(b []byte) error {
	var j registerJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}
	v, err := NewRegister(j.Value, j.Stamp)
	*r = v
	return err
}

// Item is the replicated document of one item. Adds holds the add tags with
// the stamp of each add; Removed the add tags a removal has observed; Fields
// the settings registers by field name; Hints the download hints.
type Item struct {
	Key     ItemKey
	Adds    map[Dot]HLC
	Removed map[Dot]struct{}
	Fields  map[string]Register
	Hints   map[HintKey]Register
}

// NewItem is the empty, absent document of key.
func NewItem(key ItemKey) Item {
	return Item{Key: key, Adds: map[Dot]HLC{}, Removed: map[Dot]struct{}{}, Fields: map[string]Register{}, Hints: map[HintKey]Register{}}
}

// Present reports whether some add tag is not removed. The definition is the
// same in both membership modes.
func (it Item) Present() bool {
	for d := range it.Adds {
		if _, gone := it.Removed[d]; !gone {
			return true
		}
	}
	return false
}

// holds reports whether the document still knows tag d.
func (it Item) holds(d Dot) bool {
	_, added := it.Adds[d]
	_, removed := it.Removed[d]
	return added || removed
}

var fieldPattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._-]{0,127}$`)

type addJSON struct {
	Dot   Dot `json:"dot"`
	Stamp HLC `json:"s"`
}

type hintJSON struct {
	Unit    string          `json:"unit"`
	Quality string          `json:"quality"`
	Value   json.RawMessage `json:"v"`
	Stamp   HLC             `json:"s"`
}

type itemJSON struct {
	Key     ItemKey             `json:"key"`
	Adds    []addJSON           `json:"adds,omitempty"`
	Removed []Dot               `json:"removed,omitempty"`
	Fields  map[string]Register `json:"fields,omitempty"`
	Hints   []hintJSON          `json:"hints,omitempty"`
}

// MarshalJSON writes the document with tags and hints in a stable order.
func (it Item) MarshalJSON() ([]byte, error) {
	j := itemJSON{Key: it.Key, Removed: slices.SortedFunc(maps.Keys(it.Removed), Dot.Compare), Fields: it.Fields}
	for _, d := range slices.SortedFunc(maps.Keys(it.Adds), Dot.Compare) {
		j.Adds = append(j.Adds, addJSON{Dot: d, Stamp: it.Adds[d]})
	}
	for _, k := range slices.SortedFunc(maps.Keys(it.Hints), compareHintKeys) {
		j.Hints = append(j.Hints, hintJSON{Unit: k.Unit, Quality: k.Quality, Value: it.Hints[k].Value, Stamp: it.Hints[k].Stamp})
	}
	return json.Marshal(j)
}

func compareHintKeys(a, b HintKey) int {
	return cmp.Or(cmp.Compare(a.Unit, b.Unit), cmp.Compare(a.Quality, b.Quality))
}

// UnmarshalJSON parses a document received from a peer or read back from
// storage, rejecting anything malformed.
func (it *Item) UnmarshalJSON(b []byte) error {
	var j itemJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}
	if j.Key.IsZero() {
		return errors.New("item without a key")
	}
	out := NewItem(j.Key)
	for _, step := range []func() error{
		func() error { return out.readAdds(j.Adds) },
		func() error { return out.readRemoved(j.Removed) },
		func() error { return out.readFields(j.Fields) },
		func() error { return out.readHints(j.Hints) },
	} {
		if err := step(); err != nil {
			return fmt.Errorf("item %s: %w", j.Key, err)
		}
	}
	*it = out
	return nil
}

func (it Item) checkDot(d Dot) error {
	if d.Stream.Kind != it.Key.Kind() {
		return fmt.Errorf("tag of stream %s on a %s item", d.Stream, it.Key.Kind())
	}
	return nil
}

func (it Item) readAdds(adds []addJSON) error {
	for _, a := range adds {
		if a.Stamp.IsZero() {
			return errors.New("add without a stamp")
		}
		if err := it.checkDot(a.Dot); err != nil {
			return err
		}
		it.Adds[a.Dot] = a.Stamp
	}
	return nil
}

func (it Item) readRemoved(removed []Dot) error {
	for _, d := range removed {
		if err := it.checkDot(d); err != nil {
			return err
		}
		it.Removed[d] = struct{}{}
	}
	return nil
}

func (it Item) readFields(fields map[string]Register) error {
	for name, r := range fields {
		if !fieldPattern.MatchString(name) {
			return fmt.Errorf("malformed field name %q", name)
		}
		it.Fields[name] = r
	}
	return nil
}

func (it Item) readHints(hints []hintJSON) error {
	for _, h := range hints {
		k, err := ParseHintKey(h.Unit, h.Quality)
		if err != nil {
			return err
		}
		r, err := NewRegister(h.Value, h.Stamp)
		if err != nil {
			return err
		}
		it.Hints[k] = r
	}
	return nil
}
