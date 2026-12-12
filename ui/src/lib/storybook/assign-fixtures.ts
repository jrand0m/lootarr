// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Fixtures for assigning stuck downloads: attentions, options and results (stories and tests).
import type { AssignCandidate, AssignOptions, AssignResult, AssignUnit, Attention, KindChoice, Untracked } from '../assign/model';

export const attentions = {
  unlinked: { reason: 'unlinked', message: 'Not linked to a library item: lootarr cannot import it', assignable: true },
  foreign: { reason: 'foreign-category', message: 'In the client\'s “radarr” category; lootarr files movies under “movies”', assignable: true },
  blocked: { reason: 'import-blocked', message: 'Import blocked: download has no linked movie', assignable: true },
  shadow: { reason: 'kind-off', message: 'Music is in shadow mode: lootarr watches this download and imports nothing', assignable: false },
} satisfies Record<string, Attention>;

export const kinds: KindChoice[] = [
  { kind: 'movie', category: 'movies', mode: 'active' },
  { kind: 'tv', category: 'tv', mode: 'active' },
  { kind: 'music', category: 'music', mode: 'shadow' },
  { kind: 'book', category: 'books', mode: 'active', unavailable: 'Books cannot be imported yet' },
];

const episodes = (seriesId: number, seasons: [number, number][], proposed: number[]): AssignUnit[] =>
  seasons.flatMap(([season, count]) => Array.from({ length: count }, (_, i) => ({
    item: { kind: 'tv' as const, id: seriesId * 1000 + season * 100 + i + 1 }, season, number: i + 1,
    label: `S${String(season).padStart(2, '0')}E${String(i + 1).padStart(2, '0')}${i === 0 ? ' · Pilot' : ''}`, proposed: proposed.includes(season),
  })));

const series = (id: number, title: string, year: number, exact: boolean, proposedSeasons: number[]): AssignCandidate => {
  const units = episodes(id, [[1, 8], [2, 10]], proposedSeasons);
  return { item: { kind: 'tv', id, variant: 'series' }, title, year, exact, units, links: units.filter((u) => u.proposed).map((u) => u.item) };
};

export const harbourLights = series(7, 'Harbour Lights', 2019, true, [2]);
export const harbourMaster = series(8, 'The Harbour Master', 2011, false, [2]);

export const movieCandidates: AssignCandidate[] = [
  { item: { kind: 'movie', id: 1 }, title: 'Dockside', year: 2026, exact: true, links: [{ kind: 'movie', id: 1 }] },
  { item: { kind: 'movie', id: 2 }, title: 'Dockside', year: 1987, exact: false, links: [{ kind: 'movie', id: 2 }] },
];

export const tvOptions: AssignOptions = {
  download: 41, title: 'Harbour.Lights.S02.1080p.WEB-DL.DDP5.1.H.264-GRP', downloader: 'qbit', category: 'tv-sonarr',
  attention: attentions.unlinked, kind: 'tv', kinds,
  parsed: { title: 'Harbour Lights', seasons: [2] }, candidates: [harbourLights],
};

export const movieOptions: AssignOptions = {
  download: 42, title: 'Dockside.2026.2160p.WEB-DL.DV.HDR10.H.265-GRP', downloader: 'qbit', category: 'radarr',
  attention: attentions.foreign, kind: 'movie', kinds, parsed: { title: 'Dockside', year: 2026 }, candidates: movieCandidates,
};

export const ambiguousOptions: AssignOptions = {
  ...movieOptions, download: 43, candidates: [movieCandidates[0], { ...movieCandidates[1], exact: true }],
};

export const noMatchOptions: AssignOptions = {
  download: 44, title: 'Some.Home.Video.2024.1080p-NOGRP', downloader: 'qbit', category: 'radarr', attention: attentions.unlinked,
  kind: 'movie', kinds, parsed: { title: 'Some Home Video', year: 2024 }, candidates: [],
};

export const bulkDownloads = [
  { id: 41, title: 'Harbour.Lights.S02.1080p.WEB-DL.DDP5.1.H.264-GRP' },
  { id: 42, title: 'Dockside.2026.2160p.WEB-DL.DV.HDR10.H.265-GRP' },
  { id: 43, title: 'Quay.Street.2025.1080p.BluRay.x264-GRP' },
  { id: 44, title: 'Some.Home.Video.2024.1080p-NOGRP' },
];

export const bulkPreview: AssignResult[] = [
  { id: 41, status: 'planned', category: 'movies', links: [{ kind: 'movie', id: 7 }], message: 'Would file under “movies” and link to 1 item' },
  { id: 42, status: 'planned', category: 'movies', links: [{ kind: 'movie', id: 1 }], message: 'Would file under “movies” and link to 1 item' },
  { id: 43, status: 'needs-confirmation', links: [], message: '2 library items match the release name; pick one', candidates: ambiguousOptions.candidates },
  { id: 44, status: 'planned', category: 'movies', links: [], message: 'Would file under “movies”; no library item picked, so it stays unlinked' },
];

export const bulkApplied: AssignResult[] = [
  { id: 41, status: 'assigned', category: 'movies', links: [{ kind: 'movie', id: 7 }], imported: true, message: 'Filed under “movies” and linked to 1 item; import started' },
  { id: 42, status: 'failed', links: [], message: 'category: not supported by this client' },
  { id: 43, status: 'needs-confirmation', links: [], message: '2 library items match the release name; pick one' },
  { id: 44, status: 'assigned', category: 'movies', links: [], message: 'Filed under “movies”; no library item picked, so it stays unlinked' },
];

/** Downloads a client holds that lootarr has no record of. */
const untrackedIn = (category: string) => ({ reason: 'untracked' as const, assignable: true,
  message: `Added outside lootarr: it sits in “${category}”, but lootarr has no record of it, so nothing imports it` });
export const untrackedItems: Untracked[] = [
  { client: 'qbit', id: 'A1', name: 'Dockside.2026.2160p.WEB-DL.DV.HDR10.H.265-GRP', category: 'movies', state: 'completed', progress: 1, size: 18.2e9, kind: 'movie', attention: untrackedIn('movies') },
  { client: 'qbit', id: 'B2', name: 'Harbour.Lights.S01.1080p.WEB-DL.DDP5.1.H.264-GRP', category: 'tv', state: 'seeding', progress: 1, size: 21e9, kind: 'tv', attention: untrackedIn('tv') },
  { client: 'qbit', id: 'C3', name: 'Tidewater - Low Water Mark (2024) [FLAC]', category: 'music', state: 'downloading', progress: 0.62, size: 4.1e8, kind: 'music', attention: untrackedIn('music') },
  { client: 'qbit', id: 'D4', name: 'debian-13.2.0-amd64-netinst.iso', category: 'isos', state: 'completed', progress: 1, size: 6.6e8, kind: 'movie',
    attention: { reason: 'untracked', assignable: true, message: 'Added outside lootarr in the “isos” category; lootarr does not track it' } },
];
/** Many, for paging. */
export const manyUntracked: Untracked[] = Array.from({ length: 47 }, (_, i) => ({ ...untrackedItems[i % 3], id: `M${i}`, name: `Quay.Lights.S0${1 + (i % 9)}E${String(i + 1).padStart(2, '0')}.1080p.WEB-GRP` }));
