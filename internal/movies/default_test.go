// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package movies

import (
	"errors"
	"testing"
)

func TestNewMoviesGetTheChosenDefaultProfile(t *testing.T) {
	s := New(Deps{})
	if s.defaultProfile() != DefaultProfileKey {
		t.Fatal("built-in default")
	}
	s.d.DefaultProfile = func() string { return "hd720p" }
	m, err := s.prepare(AddRequest{TMDBID: 7})
	if m.ProfileKey != "hd720p" {
		t.Fatalf("%+v %v", m, err)
	}
	s.d.DefaultProfile = func() string { return "" }
	if s.defaultProfile() != DefaultProfileKey {
		t.Fatal("empty falls back")
	}
}

func TestTMDBIDOneIsValid(t *testing.T) {
	_, err := New(Deps{RootFolders: func() []string { return []string{"/m"} }}).prepare(AddRequest{TMDBID: 1})
	var fe FieldError
	if errors.As(err, &fe) && fe.Field == "tmdbId" {
		t.Fatal(err)
	}
}

func TestNoRootFolders(t *testing.T) {
	if _, err := New(Deps{RootFolders: func() []string { return nil }}).rootFolder(""); err == nil {
		t.Fatal("a root folder without any configured")
	}
}
