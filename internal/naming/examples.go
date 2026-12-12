// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package naming

// Example is what a scheme makes of one sample: the item folder, the folder
// inside it (empty for movies) and the file.
type Example struct {
	Sample string `json:"sample"`
	Folder string `json:"folder"`
	Sub    string `json:"sub"`
	File   string `json:"file"`
}

type sample struct {
	label    string
	values   Values
	ext      string
	original string
}

// samples are fixed titles per kind: a long title, a colon in the title
// and a multi-part item (two episodes, a second disc, an edition).
var samples = map[string][]sample{
	"tv": {
		{"Long title", Values{SeriesTitle: "The Remarkably Long Chronicles of the Midnight Lighthouse Keepers", ReleaseYear: 2019,
			Season: "01", Episode: "01", EpisodeTitle: "Pilot", QualityFull: "WEBDL-1080p"}, ".mkv", "Lighthouse.Keepers.S01E01.1080p.WEB.mkv"},
		{"Colon in the title", Values{SeriesTitle: "Star Voyage: Deep Frontier", ReleaseYear: 2021,
			Season: "02", Episode: "05", EpisodeTitle: "Echoes: Part One", QualityFull: "Bluray-1080p"}, ".mkv", "Star.Voyage.S02E05.1080p.BluRay.mkv"},
		{"Multi-part", Values{SeriesTitle: "Harbor Lights", ReleaseYear: 2015,
			Season: "03", Episode: "01-E02", QualityFull: "HDTV-720p"}, ".mkv", "Harbor.Lights.S03E01E02.720p.HDTV.mkv"},
	},
	"movie": {
		{"Long title", Values{MovieTitle: "The Remarkably Unhurried Journey of a Very Patient Snail", ReleaseYear: 2014,
			QualityFull: "Bluray-1080p", ReleaseGroup: "LOOT"}, ".mkv", "Patient.Snail.2014.1080p.BluRay-LOOT.mkv"},
		{"Colon in the title", Values{MovieTitle: "Night Train: The Last Station", ReleaseYear: 2020,
			QualityFull: "WEBDL-2160p"}, ".mkv", "Night.Train.The.Last.Station.2020.2160p.WEB.mkv"},
		{"Multi-part", Values{MovieTitle: "Northern Lights", ReleaseYear: 2008, Edition: "Director's Cut",
			QualityFull: "Bluray-1080p"}, ".mkv", "Northern.Lights.2008.Directors.Cut.1080p.BluRay.mkv"},
	},
	"music": {
		{"Long title", Values{ArtistName: "The Unusually Long Named Orchestra of Distant Places", AlbumTitle: "Songs for Quiet Afternoons",
			ReleaseYear: 2011, Track: "01", TrackTitle: "Opening"}, ".flac", "01 Opening.flac"},
		{"Colon in the title", Values{ArtistName: "Echo Park", AlbumTitle: "Volume II: Reflections", ReleaseYear: 2018,
			Track: "03", TrackTitle: "Part I: Dawn"}, ".flac", "03 Part I Dawn.flac"},
		{"Multi-part", Values{ArtistName: "Harbor Lights", AlbumTitle: "Complete Sessions", ReleaseYear: 2005,
			Track: "07", TrackTitle: "Encore", Medium: "02", MediumFormat: "CD"}, ".flac", "2-07 Encore.flac"},
	},
}

// The built-in templates the importer falls back to when one does not parse.
var (
	folderDefaults = map[string]string{"tv": DefaultSeriesFolder, "movie": DefaultMovieFolder, "music": DefaultArtistFolder}
	subDefaults    = map[string]string{"tv": DefaultSeasonFolder, "music": DefaultAlbumFolder}
	fileDefaults   = map[string]string{"tv": DefaultEpisodeFile, "movie": DefaultMovieFile, "music": DefaultTrackFile}
)

// Examples renders a kind's samples with the scheme, through the same
// functions an import uses (pure); nil for a kind without naming.
func Examples(kind string, s Scheme) []Example {
	var out []Example
	for _, smp := range samples[kind] {
		e := Example{Sample: smp.label, Folder: s.FolderName(smp.values, folderDefaults[kind]),
			File: s.FileName(smp.values, fileDefaults[kind], smp.ext, smp.original)}
		if def, ok := subDefaults[kind]; ok {
			e.Sub = s.SubName(smp.values, def)
		}
		out = append(out, e)
	}
	return out
}
