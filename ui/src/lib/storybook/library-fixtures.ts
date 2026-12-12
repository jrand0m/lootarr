// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Synthetic recycle area and unmapped files for the Library page stories, at the fixed "now" of
// fixtures.ts. Not a design-system component.
import type { RecycledFile, RecycleSummary, Suggestion, UnmappedEntry, UnmappedSummary } from '../../app/api/types';
import { NOW } from './fixtures';

const hour = 3_600_000, day = 24 * hour;
const at = (ms: number) => new Date(NOW + ms).toISOString();

const recycled = (o: Partial<RecycledFile> & Pick<RecycledFile, 'id' | 'originalPath'>): RecycledFile => ({
  recyclePath: `/media/.lootarr-recycle/${o.id}/${o.originalPath.split('/').pop()}`, items: [{ ref: { kind: 'movie', id: 12 }, title: 'Dockside' }],
  kind: 'movie', reason: 'upgrade-replaced', size: 1_600_000_000, recycledAt: at(-2 * day), expiresAt: null, kept: true, availability: 'available',
  restorable: true, occupied: false, ...o,
});

/** The recycle area while the purge runs in dry-run: every file is kept. */
export const recycledRows: RecycledFile[] = [
  recycled({ id: 41, originalPath: '/media/movies/Dockside (2026)/Dockside (2026) WEBDL-720p.mkv', occupied: true }),
  recycled({ id: 42, originalPath: '/media/tv/The Long Haul/Season 02/The Long Haul S02E03 HDTV-720p.mkv', kind: 'tv', size: 820_000_000,
    items: [{ ref: { kind: 'tv', id: 203 }, title: 'The Long Haul · S02E03' }], recycledAt: at(-5 * hour), occupied: true }),
  recycled({ id: 43, originalPath: '/media/movies/Quay Lights (2019)/Quay Lights (2019) Bluray-1080p.mkv', reason: 'item-deleted', items: null,
    size: 9_400_000_000, recycledAt: at(-6 * day) }),
  recycled({ id: 44, originalPath: '/media/music/Harbour Lights/Tide Tables (2025)/04 - Dry Dock.flac', kind: 'music', reason: 'restore', size: 31_000_000,
    items: [{ ref: { kind: 'music', id: 9 }, title: 'Dry Dock' }], recycledAt: at(-1 * day) }),
  recycled({ id: 45, originalPath: '/mnt/archive/movies/Low Water (2021)/Low Water (2021) WEBDL-1080p.mkv', availability: 'unavailable', restorable: false,
    items: [{ ref: { kind: 'movie', id: 31 }, title: 'Low Water' }], size: 4_200_000_000, recycledAt: at(-3 * day) }),
  recycled({ id: 46, originalPath: '/media/movies/Pilot Boat (2024)/Pilot Boat (2024) HDTV-720p.mkv', availability: 'gone', restorable: false, reason: 'adopt',
    items: [{ ref: { kind: 'movie', id: 33 }, title: 'Pilot Boat' }], size: 0, recycledAt: at(-4 * day) }),
];

/** The same files once the purge runs: each has its expiry. */
export const recycledLiveRows: RecycledFile[] = recycledRows.map((r) => ({
  ...r, kept: false, expiresAt: new Date(Date.parse(r.recycledAt) + 7 * day).toISOString(),
}));

export const recycleSummary: RecycleSummary = { count: 6, size: 16_051_000_000, purgeMode: 'dry-run', keepDays: 7 };
export const recycleLiveSummary: RecycleSummary = { ...recycleSummary, purgeMode: 'live' };

const movie = (id: number, title: string, o: Partial<Suggestion> = {}): Suggestion => ({
  items: [{ ref: { kind: 'movie', id }, title }], label: title, confidence: 'high', reasons: ['title and year match', 'folder names the movie'], hasFile: false, ...o,
});
const unmapped = (o: Partial<UnmappedEntry> & Pick<UnmappedEntry, 'id' | 'root' | 'folder' | 'path'>): UnmappedEntry => ({
  kind: 'movie', size: 2_300_000_000, modifiedAt: at(-3 * day), firstSeen: at(-2 * hour), lastSeen: at(-2 * hour), suggestions: [], ignored: false, available: true, ...o,
});

/** Unmapped files across three root folders, grouped by folder as the API orders them. */
export const unmappedRows: UnmappedEntry[] = [
  unmapped({ id: 1, root: '/media/movies', folder: 'Berth Seven (2023)', path: '/media/movies/Berth Seven (2023)/Berth.Seven.2023.1080p.WEB.mkv',
    suggestions: [movie(51, 'Berth Seven (2023)')] }),
  unmapped({ id: 2, root: '/media/movies', folder: 'Dockside', path: '/media/movies/Dockside/Dockside.2025.720p.mkv',
    suggestions: [movie(12, 'Dockside (2026)', { confidence: 'medium', reasons: ['year is one off (2025)'], hasFile: true }), movie(14, 'Dockside Nights (2019)', { confidence: 'low' })] }),
  unmapped({ id: 3, root: '/media/movies', folder: 'Dockside', path: '/media/movies/Dockside/Dockside.2025.720p.sample.mkv', size: 40_000_000,
    suggestions: [movie(12, 'Dockside (2026)', { confidence: 'low', reasons: ['only the folder matches'] })] }),
  unmapped({ id: 4, root: '/media/movies', folder: '', path: '/media/movies/home-video-2024.mp4', size: 690_000_000 }),
  unmapped({ id: 5, root: '/media/tv', folder: 'The Long Haul/Season 02', path: '/media/tv/The Long Haul/Season 02/The.Long.Haul.S02E05E06.1080p.mkv', kind: 'tv',
    suggestions: [{ items: [{ ref: { kind: 'tv', id: 205 }, title: 'S02E05' }, { ref: { kind: 'tv', id: 206 }, title: 'S02E06' }], label: 'The Long Haul · S02E05–E06',
      confidence: 'high', reasons: ['series folder and episode numbers match'], hasFile: false }] }),
  unmapped({ id: 6, root: '/media/music', folder: 'Harbour Lights/Tide Tables (2025)', path: '/media/music/Harbour Lights/Tide Tables (2025)/07 - Slack Water.flac',
    kind: 'music', size: 29_000_000, available: false,
    suggestions: [{ items: [{ ref: { kind: 'music', id: 17 }, title: 'Slack Water' }], label: 'Harbour Lights · Tide Tables · Track 7', confidence: 'high',
      reasons: ['album folder and track number match'], hasFile: false }] }),
];

export const ignoredRows: UnmappedEntry[] = [
  unmapped({ id: 9, root: '/media/movies', folder: 'Extras', path: '/media/movies/Extras/making-of.mkv', ignored: true, size: 410_000_000 }),
];

export const unmappedSummary: UnmappedSummary = {
  count: 6, ignored: 1, byConfidence: { high: 3, medium: 1, low: 1, none: 1 }, lastScan: { at: at(-2 * hour), tookMs: 2140, result: 'ok' }, scanning: false,
  roots: [
    { path: '/media/movies', kind: 'movie', available: true, count: 4 }, { path: '/media/tv', kind: 'tv', available: true, count: 1 },
    { path: '/media/music', kind: 'music', available: false, count: 1 },
  ],
};
export const notScannedSummary: UnmappedSummary = { count: 0, ignored: 0, byConfidence: { high: 0, medium: 0, low: 0, none: 0 }, lastScan: null, scanning: false,
  roots: unmappedSummary.roots.map((r) => ({ ...r, available: true, count: 0 })) };
