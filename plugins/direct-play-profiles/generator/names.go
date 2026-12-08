// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

// labels are the plain names of vocabulary values, used in the explanation
// only (the main flow avoids format names).
var labels = map[string]string{
	"video/h264": "H.264", "video/h264-10bit": "10-bit H.264", "video/h265": "HEVC", "video/h265-10bit": "10-bit HEVC",
	"video/av1": "AV1", "video/vp9": "VP9", "video/xvid": "XviD", "video/vc1": "VC-1", "video/mpeg2": "MPEG-2",
	"hdr/hdr10": "HDR10", "hdr/hdr10plus": "HDR10+", "hdr/dv": "Dolby Vision", "hdr/dv-p5": "Dolby Vision without HDR10 (profile 5)",
	"hdr/hlg":   "HLG",
	"audio/aac": "AAC", "audio/ac3": "Dolby Digital", "audio/eac3": "Dolby Digital Plus", "audio/eac3-atmos": "Dolby Atmos (Dolby Digital Plus)",
	"audio/dts": "DTS", "audio/dts-hd": "DTS-HD", "audio/dts-x": "DTS:X", "audio/truehd": "Dolby TrueHD",
	"audio/truehd-atmos": "Dolby Atmos (TrueHD)", "audio/flac": "FLAC", "audio/opus": "Opus", "audio/mp3": "MP3", "audio/lpcm": "LPCM",
	"container/mkv": "MKV", "container/mp4": "MP4", "container/avi": "AVI", "container/ts": "MPEG-TS", "container/iso": "disc images (ISO)",
	"subtitle/srt": "SRT", "subtitle/ass": "ASS", "subtitle/pgs": "PGS", "subtitle/vobsub": "VobSub",
}

// label names a vocabulary row.
func label(key string) string {
	if l, ok := labels[key]; ok {
		return l
	}
	return key
}

// dimNames are the explanation's names of the dimensions.
var dimNames = map[string]string{"video": "Video", "hdr": "HDR", "audio": "Sound", "container": "File types", "subtitle": "Subtitles"}
