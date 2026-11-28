package tv

import "testing"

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
