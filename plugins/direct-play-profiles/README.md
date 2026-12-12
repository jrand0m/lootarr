# Direct-play profiles

A profile-provider module for lootarr. You describe the place you watch,
from the screen through the box and the player app to the sound system, and
how big files should be; the module declares custom formats and quality
profiles that only accept releases every chosen device plays directly, and
lootarr keeps them up to date when you change the settings or update the
module. lootarr works fully without it.

The module has no network access and no secrets: everything it knows is in
`data/`.

## What it creates

Per place (up to four):

- **Plays on <group>**: the video and sound formats every device plays.
- **Won't play on <group>: video / 10-bit video / sound / HDR / Dolby Vision
  without HDR10 / file type / discs and remuxes**: reject formats listing what
  at least one device cannot play. They list the values that do not play, so
  a release title that does not name a codec or a sound format is never
  rejected for it; the explanation says which checks only happen when the
  title says.
- **HDR on <group>**: a bonus for HDR formats every device plays.
- One profile per size you pick (Low, Medium, High, Ultra), named
  "<Size> · <group>", with size limits per quality in MB per minute, web and
  Blu-ray encodes only, upgrades until the top resolution of the size. A size
  is capped at the lowest maximum resolution of the group; two sizes that end
  up allowing the same are merged.

A value counts as playable only when every device in the group plays it
directly (an HDR format through its fallback, a sound format through
pass-through when you answer yes to the receiver question). Anything no
source confirms counts as not playable.

## The playback chain

A place may name its screen, its player app and its sound system next to
its boxes; each is optional ("Not set"), and a place that names none of
them works exactly as a plain device group.

- **Screen**: the top resolution is the lower of the screen's and the
  boxes'; HDR formats the screen does not show are rejected (HDR10+ shows as
  HDR10 on an HDR10 screen). "Enter your screen yourself" takes a
  resolution and the HDR formats it shows.
- **Player app**: Plex and Jellyfin repackage a file the box cannot open
  (MKV, AVI, MPEG-TS) without converting it, so those play; sound they
  convert on the server and image subtitles they burn in are allowed with a
  penalty (**Sound converted for <place>**, −50), so a release that plays
  directly wins. The app never adds a video format. "The box's own player"
  plays only what the box plays.
- **Sound system**: a format the box only passes through plays when the
  sound system decodes it. With surround sound, Dolby Digital and Dolby
  Digital Plus releases that play without converting get **Surround on
  <place>** (+25), and Dolby Atmos in Dolby Digital Plus gets **Dolby Atmos
  on <place>** (+25) when the sound system plays Atmos.
- **Your own answers**: `row=supported|unsupported|penalty` lines (for
  example `container/mkv=unsupported`) win over the data and are listed as
  set by you in the explanation.
- **Most GB per movie / per episode**: the profile's own size ceilings;
  nothing over them is grabbed, and the per-quality limits are lowered to
  fit a two-hour movie and a 45-minute episode. A file you already have
  over a limit stays until you choose to replace it.
- **Upgrades**: until good enough (the default: up to a file that plays
  directly at the top quality), keep improving (also chase the preferred
  sound) or never.

## The any-device baseline

"Any device" is a conservative baseline that plays everywhere: H.264 8-bit
video up to 1080p, AAC stereo sound, SDR, in MP4 or MKV. It is chosen on its
own; picking another device clears it.

## Data format

`data/devices.json` (schema 2) lists `families` (`id`, `label`, `order`),
`sources` (`id`, `title`, `url`, `checked` as YYYY-MM-DD) and `devices`
(`id`, `family`, `label`, `year`, `status` `active` or `retired`,
`exclusive`, `inherits`, `rows`). Every device has one row per capability:

| Rows | Values | States |
| --- | --- | --- |
| `resolution/max`, `framerate/max` | a number | `value`, or `{"state": "unknown"}` |
| `container/*` | mkv, mp4, avi, ts, iso | supported, unsupported, unknown |
| `video/*` | h264, h264-10bit, h265, h265-10bit, av1, vp9, xvid, vc1, mpeg2 | supported, unsupported, unknown |
| `hdr/*` | hdr10, hdr10plus, dv, dv-p5, hlg | supported, fallback, unsupported, unknown |
| `audio/*` | aac, ac3, eac3, eac3-atmos, dts, dts-hd, dts-x, truehd, truehd-atmos, flac, opus, mp3, lpcm | supported, passthrough, unsupported, unknown (`channels`) |
| `subtitle/*` | srt, ass, pgs, vobsub | supported, unsupported, unknown |

Schema 2 adds `screens`, `apps` and `sounds`: parts with `id`, `label`,
`text`, `status` and `rows`. A screen has `display/resolution` and
`display/hdr/*` (supported or unsupported); a sound system has
`sink/pcm-channels` (2, 6 or 8), `sink/atmos` and `sink/decode/*` (ac3,
eac3, truehd, dts, dts-hd); an app lists `container/*`, `audio/*` and
`subtitle/*` rows as `serverRemux`, `serverAudioConvert` or `burnIn`. Ids
are unique across devices and parts. Generic screens and sound systems
(a 1080p TV, TV speakers) use the source `generic`.

`dv` is Dolby Vision with an HDR10 base (profiles 7 and 8); `dv-p5` is
profile 5. A device that `inherits` another starts from its rows and lists
only what differs (one step, no chains). `data/tiers.json` holds the sizes.

## Adding a device

1. Add the device to `data/devices.json` with every row; write
   `{"state": "unknown"}` where no source says.
2. Every row that is not unknown names a source in `sources` with its URL and
   the date you checked it.
3. Add its id to `testdata/known-ids.txt`. Ids are never reused or removed:
   set `"status": "retired"` instead.
4. Run `go generate` in this folder to refresh `manifest.json`, then
   `go test ./plugins/direct-play-profiles/...` and review the golden files
   (`-update` rewrites them).

## Sources

Rows come only from manufacturer and platform pages: device technical
specifications, developer device specifications, support articles and
browser vendor documentation. Device profiles of media servers, other
projects, reviews and forums are not sources for what a device plays; what
a player app's server converts comes from that app maker's own
documentation.

## Reusing the generator

`generator` takes a decoded catalogue and tier table as values, so another
module can use it with its own data files.
