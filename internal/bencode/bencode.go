// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package bencode reads BitTorrent's bencoding (tracker replies, .torrent
// files).
package bencode

import (
	"bytes"
	"errors"
	"strconv"
)

// maxDepth bounds how deeply lists and dictionaries may nest in a reply.
const maxDepth = 32

var errBencode = errors.New("malformed bencode")

// decoder reads one bencoded value: integers become int64, byte strings
// string, lists []any and dictionaries map[string]any.
type decoder struct {
	data []byte
	pos  int
}

// Decode returns the first bencoded value in data; anything after it is ignored.
func Decode(data []byte) (any, error) {
	d := &decoder{data: data}
	return d.value(0)
}

// at reports whether the cursor is on c.
func (d *decoder) at(c byte) bool { return d.pos < len(d.data) && d.data[d.pos] == c }

func (d *decoder) value(depth int) (any, error) {
	if d.pos >= len(d.data) {
		return nil, errBencode
	}
	switch c := d.data[d.pos]; {
	case c == 'i':
		return d.integer()
	case c == 'l':
		return d.list(depth + 1)
	case c == 'd':
		return d.dict(depth + 1)
	case c >= '0' && c <= '9':
		return d.str()
	}
	return nil, errBencode
}

// upTo returns the text between the cursor and the next sep and moves past sep.
func (d *decoder) upTo(sep byte) ([]byte, error) {
	text, _, found := bytes.Cut(d.data[d.pos:], []byte{sep})
	if !found {
		return nil, errBencode
	}
	d.pos += len(text) + 1
	return text, nil
}

func (d *decoder) integer() (any, error) {
	d.pos++
	text, err := d.upTo('e')
	if err != nil {
		return nil, err
	}
	return strconv.ParseInt(string(text), 10, 64)
}

func (d *decoder) str() (string, error) {
	text, err := d.upTo(':')
	if err != nil {
		return "", err
	}
	n, err := strconv.Atoi(string(text))
	if err != nil || n > len(d.data)-d.pos {
		return "", errBencode
	}
	d.pos += n
	return string(d.data[d.pos-n : d.pos]), nil
}

// items reads values until the closing 'e', handing each to add.
func (d *decoder) items(depth int, add func() error) error {
	if depth > maxDepth {
		return errBencode
	}
	d.pos++
	for !d.at('e') {
		if err := add(); err != nil {
			return err
		}
	}
	d.pos++
	return nil
}

func (d *decoder) list(depth int) (any, error) {
	out := []any{}
	err := d.items(depth, func() error {
		v, err := d.value(depth)
		out = append(out, v)
		return err
	})
	return out, err
}

func (d *decoder) dict(depth int) (any, error) {
	out := map[string]any{}
	err := d.items(depth, func() error {
		key, err := d.str()
		if err != nil {
			return err
		}
		out[key], err = d.value(depth)
		return err
	})
	return out, err
}
