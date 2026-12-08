// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tv

import (
	"errors"
	"testing"
)

func TestNewSeriesGetTheChosenDefaultProfile(t *testing.T) {
	s := New(Deps{})
	if s.defaultProfile() != DefaultProfileKey {
		t.Fatal("built-in default")
	}
	s.d.DefaultProfile = func() string { return "hd720p" }
	ser, _, _ := s.prepare(AddRequest{TMDBID: 7})
	if ser.ProfileKey != "hd720p" {
		t.Fatalf("%+v", ser)
	}
	s.d.DefaultProfile = func() string { return "" }
	if s.defaultProfile() != DefaultProfileKey {
		t.Fatal("empty falls back")
	}
}

func TestTMDBIDOneIsValidForSeries(t *testing.T) {
	_, _, err := New(Deps{RootFolders: func() []string { return []string{"/t"} }}).prepare(AddRequest{TMDBID: 1})
	var fe FieldError
	if errors.As(err, &fe) && fe.Field == "tmdbId" {
		t.Fatal(err)
	}
}
