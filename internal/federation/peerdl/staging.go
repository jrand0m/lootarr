// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const partialSuffix = ".partial"

// Staging is the folder one transfer writes into. Names are relative, clean
// and stay inside it. A file lives as name+".partial" until it is committed.
type Staging interface {
	// Size is the number of bytes on disk for name: of its partial file, or of
	// the committed file when committed is true. Zero when there is nothing.
	Size(name string) (n int64, committed bool, err error)
	// Append opens the partial file at its end, creating it when needed.
	Append(name string) (io.WriteCloser, error)
	// Read opens the partial file, or the committed one when there is none.
	Read(name string) (io.ReadCloser, error)
	// Commit gives the partial file its final name.
	Commit(name string) error
	// Discard removes the partial and the committed file; nothing there is fine.
	Discard(name string) error
	// Clear removes the whole folder.
	Clear() error
}

// DirStaging is Staging on a directory.
type DirStaging struct{ root string }

// NewDirStaging stages into root, created on first write.
func NewDirStaging(root string) *DirStaging { return &DirStaging{root: root} }

func (d *DirStaging) path(name string) (string, error) {
	if !validName(name) {
		return "", fmt.Errorf("unsafe file name %q", name)
	}
	return filepath.Join(d.root, filepath.FromSlash(name)), nil
}

// validName accepts only clean relative names that stay below their folder.
func validName(name string) bool {
	return name != "" && name != "." && !strings.ContainsRune(name, '\\') && filepath.IsLocal(filepath.FromSlash(name)) &&
		filepath.ToSlash(filepath.Clean(filepath.FromSlash(name))) == name
}

func (d *DirStaging) Size(name string) (int64, bool, error) {
	p, err := d.path(name)
	if err != nil {
		return 0, false, err
	}
	if fi, err := os.Stat(p + partialSuffix); err == nil {
		return fi.Size(), false, nil
	}
	fi, err := os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return fi.Size(), true, nil
}

func (d *DirStaging) Append(name string) (io.WriteCloser, error) {
	p, err := d.path(name)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(p+partialSuffix, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

func (d *DirStaging) Read(name string) (io.ReadCloser, error) {
	p, err := d.path(name)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p + partialSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return os.Open(p)
	}
	return f, err
}

func (d *DirStaging) Commit(name string) error {
	p, err := d.path(name)
	if err != nil {
		return err
	}
	return os.Rename(p+partialSuffix, p)
}

func (d *DirStaging) Discard(name string) error {
	p, err := d.path(name)
	if err != nil {
		return err
	}
	return errors.Join(ignoreMissing(os.Remove(p+partialSuffix)), ignoreMissing(os.Remove(p)))
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (d *DirStaging) Clear() error { return os.RemoveAll(d.root) }
