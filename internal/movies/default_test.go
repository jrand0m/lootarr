package movies

import "testing"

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
