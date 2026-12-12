// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jrand0m/lootarr/internal/bencode"
)

// File is one file of a torrent.
type File struct {
	Path string `json:"p"` // relative to the save path, root folder included
	Size int64  `json:"s"`
}

// Metainfo is what lootarr reads from a .torrent file.
type Metainfo struct {
	Name     string
	Files    []File
	Trackers []string // announce and announce-list, once each, as written
	Private  bool
}

var errMetainfo = errors.New("malformed torrent metadata")

// ParseMetainfo reads a .torrent file. File paths are joined with "/" below
// the torrent's root folder (multi-file) or are its name (single file); a
// path element that could leave the save path is an error.
func ParseMetainfo(b []byte) (Metainfo, error) {
	v, err := bencode.Decode(b)
	if err != nil {
		return Metainfo{}, fmt.Errorf("torrent metadata: %w", err)
	}
	top, err := as[map[string]any](v)
	if err != nil {
		return Metainfo{}, err
	}
	info, err := as[map[string]any](top["info"])
	if err != nil {
		return Metainfo{}, err
	}
	name, err := element(info["name"])
	if err != nil {
		return Metainfo{}, err
	}
	files, err := infoFiles(name, info)
	if err != nil {
		return Metainfo{}, err
	}
	return Metainfo{Name: name, Files: files, Trackers: announces(top), Private: info["private"] == int64(1)}, nil
}

// as reads a decoded value as T.
func as[T any](v any) (T, error) {
	t, ok := v.(T)
	if !ok {
		return t, errMetainfo
	}
	return t, nil
}

// element reads one path element: a non-empty name that is neither "." nor
// ".." and holds no separator or NUL.
func element(v any) (string, error) {
	s, err := as[string](v)
	if err != nil || s == "" || s == "." || s == ".." || strings.ContainsAny(s, "/\\\x00") {
		return "", errMetainfo
	}
	return s, nil
}

// size reads a file length, which may not be negative.
func size(v any) (int64, error) {
	n, err := as[int64](v)
	if n < 0 {
		return n, errMetainfo
	}
	return n, err
}

func infoFiles(name string, info map[string]any) ([]File, error) {
	list, multi := info["files"]
	if !multi {
		n, err := size(info["length"])
		return []File{{Path: name, Size: n}}, err
	}
	entries, err := as[[]any](list)
	files := make([]File, 0, len(entries))
	for _, e := range entries {
		f, err := entryFile(name, e)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, err
}

func entryFile(root string, e any) (File, error) {
	entry, err := as[map[string]any](e)
	if err != nil {
		return File{}, err
	}
	n, err := size(entry["length"])
	if err != nil {
		return File{}, err
	}
	p, err := joinPath(root, entry["path"])
	return File{Path: p, Size: n}, err
}

func joinPath(root string, v any) (string, error) {
	parts, err := as[[]any](v)
	if err != nil || len(parts) == 0 {
		return "", errMetainfo
	}
	out := root
	for _, p := range parts {
		s, err := element(p)
		if err != nil {
			return "", err
		}
		out += "/" + s
	}
	return out, nil
}

// announces merges announce and every tier of announce-list; entries of the
// wrong type are skipped.
func announces(top map[string]any) []string {
	out := newUniq()
	add := func(v any) {
		s, _ := v.(string)
		out.add(s)
	}
	add(top["announce"])
	tiers, _ := top["announce-list"].([]any)
	for _, tier := range tiers {
		urls, _ := tier.([]any)
		for _, u := range urls {
			add(u)
		}
	}
	return out.list
}
