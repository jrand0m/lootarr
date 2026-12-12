// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package naming

import "testing"

func TestBookTokens(t *testing.T) {
	v := Values{AuthorName: "Ada Quill", BookTitle: "Glass Rivers", BookSeries: "Water Cycle", SeriesPosition: "2",
		BookFormat: "audiobook", Part: "07", ReleaseYear: 1998, Edition: "Revised"}
	cases := map[string]string{
		DefaultBook().Folder + "/" + DefaultBook().Sub + "/" + DefaultBook().File:     "Ada Quill/Glass Rivers (1998)/Ada Quill - Glass Rivers - 07.m4b",
		"{Book Series}{ #Series Position} - {Book Title} ({Book Format}){ [Edition]}": "Water Cycle #2 - Glass Rivers (audiobook) [Revised].m4b",
		"{Series Title}{ - Book Title}":                                               "- Glass Rivers.m4b",
	}
	for tmpl, want := range cases {
		if got, warns := (Options{Extension: "m4b"}).Preview(tmpl, v); got != want {
			t.Errorf("%q: %q %v, want %q", tmpl, got, warns, want)
		}
	}
	single := Values{AuthorName: "Ada Quill", BookTitle: "Glass Rivers"}
	if got, _ := (Options{Extension: "epub"}).Preview(DefaultBookFile+"{ (Book Series)}{ #Series Position}", single); got != "Ada Quill - Glass Rivers.epub" {
		t.Fatalf("optional blocks vanish: %q", got)
	}
	tv := Values{SeriesTitle: "Show", Season: "01", Episode: "02"}
	if got, _ := (Options{}).Preview(DefaultEpisodeFile, tv); got != "Show - S01E02" {
		t.Fatalf("series title still parses: %q", got)
	}
	d := DefaultBook()
	if !d.Rename || d.Colon != ColonSmart || d.Folder != DefaultAuthorFolder || d.Sub != DefaultBookFolder || d.File != DefaultBookFile {
		t.Fatalf("%+v", d)
	}
}
