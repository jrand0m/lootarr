// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// API-shaped synthetic data for the screen stories (ScreenStory + fake-api): the same JSON the
// server sends, so the shipped screens render it unchanged. Invented titles; times are relative to
// the moment the story opens, because the shipped screens read the real clock ("3 min ago").
import type {
  Album, BlocklistEntry, Download, Episode, HistoryEntry, IntegrationHealth, JobState, Movie, QualityProfile, SystemStatus, WantedEntry, WantedEpisode,
} from '../../app/api/types';
import { items, type Routes } from './fake-api';

const at = (minutesAgo: number) => new Date(Date.now() - minutesAgo * 60_000).toISOString();
const ahead = (minutes: number) => at(-minutes);

/** A title long enough to test wrapping and truncation everywhere it shows. */
export const longTitle = 'The Extraordinarily Long and Winding Chronicle of the Harbour Master Who Counted Every Single Ship That Ever Docked';

const titles = ['Dockside', 'Low Tide', 'Lantern Bay', 'The Quiet Pier', 'Saltwater Letters', 'North Breakwater', 'Gull Season', 'Ferry at Dawn'];

export const storyMovies: Movie[] = titles.map((title, i) => ({
  id: i + 1, tmdbId: 9100 + i, title, year: 2019 + (i % 7), monitored: i !== 5, minAvailability: 'released', profileKey: 'hd',
  rootFolder: '/data/media/movies', path: `/data/media/movies/${title} (${2019 + (i % 7)})`, addedAt: at(60 * 24 * (i + 3)), ...(i % 3 ? { fileId: 300 + i } : {}),
}));

export const storyProfiles: QualityProfile[] = [
  { key: 'hd', name: 'HD', cutoff: 'bluray-1080p', upgrades: true, isDefault: true },
  { key: 'uhd', name: 'Ultra HD', cutoff: 'bluray-2160p', upgrades: true },
];

export const storyStatus: SystemStatus = {
  version: '0.16.1', uptimeSeconds: 3 * 86_400 + 4_210, configSource: { kind: 'file', path: '/config/lootarr.yaml' }, enabledKinds: ['tv', 'movie', 'music'], pluginCount: 4,
  build: { version: '0.16.1', commit: '3f9c2a17d0e4b6a8c1f2e3d4a5b6c7d8e9f0a1b2', tag: 'v0.16.1', goVersion: 'go1.27.4', buildDate: '2026-11-20T09:12:00Z', dirty: false },
};

const dl = (id: number, movie: number, title: string, state: Download['state'], o: Partial<Download> = {}): Download => ({
  id, downloader: 'qbittorrent', downloadId: `h${id}`, protocol: 'torrent', kind: 'movie', grabId: 500 + id, title, state,
  links: [{ item: { kind: 'movie', id: movie }, status: 'pending' }], progress: 0.42, size: 8.4e9, downloaded: 3.5e9,
  speed: 4_200_000, eta: 1_260, seeders: 31, peers: 6, category: 'movies', held: false, addedAt: at(40 + id), ...o,
});

export const storyQueue: Download[] = [
  dl(1, 1, 'Dockside.2026.1080p.BluRay.x264-HARBOUR', 'downloading', { progress: 0.71 }),
  dl(2, 2, 'Low.Tide.2024.2160p.WEB-DL.DDP5.1-PIER', 'downloading', { progress: 0.18, speed: 11_800_000 }),
  dl(3, 3, 'Lantern.Bay.2023.1080p.WEB-DL-GULL', 'stalled', { progress: 0.54, speed: 0, seeders: 0, statusReason: 'No seeders for 2 h' }),
  dl(4, 4, 'The.Quiet.Pier.2022.1080p.BluRay-DOCK', 'import-blocked', { progress: 1, speed: 0, statusReason: 'Sample file only: the main video is missing' }),
  dl(5, 7, 'Gull.Season.2025.720p.WEB-FERRY', 'queued', { progress: 0, speed: 0 }),
  dl(6, 8, 'Ferry.at.Dawn.2021.1080p.WEB-DL-NORTH', 'failed', { progress: 0.03, speed: 0, statusReason: 'The tracker removed the torrent' }),
];

export const storyHealth: IntegrationHealth[] = [
  { ref: { type: 'indexer', key: 'harbour' }, status: 'ok', since: at(600), lastOkAt: at(2), consecutiveFailures: 0 },
  { ref: { type: 'indexer', key: 'dock_feeds' }, status: 'backed_off', since: at(25), lastErrorClass: 'rate_limited', lastErrorMessage: 'Asked to wait 15 minutes', consecutiveFailures: 2, nextRetryAt: ahead(12) },
  { ref: { type: 'downloader', key: 'qbittorrent' }, status: 'ok', since: at(900), lastOkAt: at(1), consecutiveFailures: 0 },
  { ref: { type: 'metadata', key: 'tmdb' }, status: 'ok', since: at(2000), lastOkAt: at(3), consecutiveFailures: 0 },
  { ref: { type: 'rootFolder', key: '/data/media/music' }, status: 'failing', since: at(14), lastErrorClass: 'not_writable', lastErrorMessage: 'The folder is read-only', consecutiveFailures: 5, fixHint: 'Mount the music share read-write' },
];

const ev = (id: number, type: string, minutes: number, title: string, data: Record<string, unknown> = {}): HistoryEntry => ({
  id, event: { eventId: `e${id}`, type, occurredAt: at(minutes), actor: id % 3 ? 'system' : 'user:owner', mediaKind: 'movie', items: [{ ref: { kind: 'movie', id }, title }], data },
});

export const storyHistory: HistoryEntry[] = [
  ev(1, 'grab.sent', 3, 'Dockside', { release: { title: 'Dockside.2026.1080p.BluRay.x264-HARBOUR' } }),
  ev(2, 'import.completed', 18, 'North Breakwater', { path: '/data/media/movies/North Breakwater (2020)' }),
  ev(3, 'download.failed', 31, 'Ferry at Dawn', { reason: 'The tracker removed the torrent' }),
  ev(4, 'import.blocked', 44, 'The Quiet Pier', { reason: 'Sample file only: the main video is missing' }),
  ev(5, 'item.added', 70, 'Gull Season'),
  ev(6, 'blocklist.added', 95, 'Lantern Bay', { release: { title: 'Lantern.Bay.2023.CAM-NOPE' }, reason: 'Fake release' }),
];

export const storyWanted: WantedEntry[] = storyMovies.filter((m) => !m.fileId).map((movie, i) => ({
  movie, reason: 'missing', available: i !== 1,
  search: { lastSearched: at(120 + i * 30), nextEligible: ahead(60), misses: i, lastResult: { indexers: 3, failed: i === 2 ? 1 : 0, releases: 4 - i, accepted: i ? 0 : 1 } },
}));

export const storyBlocklist: BlocklistEntry[] = [
  { id: 1, item: { kind: 'movie', id: 3 }, release: { indexer: 'harbour', title: 'Lantern.Bay.2023.CAM-NOPE', infoHash: 'a1b2c3' }, source: 'user', reason: 'Fake release', addedAt: at(95) },
  { id: 2, item: { kind: 'movie', id: 8 }, release: { indexer: 'dock_feeds', title: 'Ferry.at.Dawn.2021.1080p.WEB-DL-NORTH' }, source: 'download.failed', reason: 'The tracker removed the torrent', addedAt: at(31) },
  { id: 3, item: { kind: 'movie', id: 4 }, release: { indexer: 'harbour', title: 'The.Quiet.Pier.2022.1080p.BluRay-DOCK' }, source: 'import.blocked', reason: 'Sample file only: the main video is missing', addedAt: at(44) },
  { id: 4, item: { kind: 'movie', id: 2 }, release: { title: `${longTitle.replaceAll(' ', '.')}.2024.2160p.REMUX-OVERLONG` }, source: 'rule', reason: 'Larger than the profile allows for 2160p (92 GB over 60 GB)', addedAt: at(400) },
];

const episode = (id: number, season: number, number: number, title: string): Episode => ({
  id, seriesId: 7, season, number, title, airAt: at(60 * 24 * (30 - number)), monitored: true, inMetadata: true, status: 'missing',
});
export const storyWantedEpisodes: WantedEpisode[] = [
  ...[1, 2, 3, 4].map((n) => ({ episode: episode(10 + n, 2, n, `Harbour Lights, part ${n}`), series: { id: 7, title: 'Lantern Keepers', year: 2023 }, reason: 'missing' as const, available: true })),
  { episode: episode(30, 1, 6, longTitle), series: { id: 9, title: 'Saltwater Letters', year: 2021 }, reason: 'cutoff_unmet', available: true },
  { episode: episode(31, 3, 1, 'Fog Horn'), series: { id: 9, title: 'Saltwater Letters', year: 2021 }, reason: 'missing', available: false },
];

const album = (id: number, title: string, year: number): Album => ({
  id, artistId: 1, mbid: `mb-${id}`, title, primaryType: 'album', secondaryTypes: null, releaseDate: `${year}-03-14`, monitored: true, editionLocked: false,
  mediumCount: 1, trackCount: 11, durationSec: 2_820,
});
export const storyWantedAlbums = [
  { album: album(1, 'Low Tide Sessions', 2024), artist: { id: 1, name: 'The Breakwaters' }, reason: 'missing', files: 0 },
  { album: album(2, 'Gull Songs', 2022), artist: { id: 1, name: 'The Breakwaters' }, reason: 'missing', files: 3 },
  { album: album(3, longTitle, 2019), artist: { id: 2, name: 'Lantern Choir' }, reason: 'missing', files: 0 },
];

const job = (name: string, o: Partial<JobState> = {}): JobState => ({
  name, enabled: true, heavy: false, running: false, lastStart: at(30), lastFinish: at(29), lastResult: 'ok', failures: 0, nextRun: ahead(30), intervalSeconds: 3600, ...o,
});
export const storyJobs: JobState[] = [
  job('rss-sync', { intervalSeconds: 900, nextRun: ahead(6) }),
  job('refresh-metadata', { heavy: true, running: true, lastFinish: undefined, intervalSeconds: 43_200 }),
  job('missing-search', { lastResult: 'failed', lastError: 'Two of three indexers did not answer', failures: 2 }),
  job('housekeeping', { intervalSeconds: 86_400 }),
  job('backup', { enabled: false, lastResult: '', lastStart: undefined, lastFinish: undefined, nextRun: undefined, intervalSeconds: 604_800 }),
];

/** What the shell and every screen ask for, ready to override per story. */
export const baseRoutes: Routes = {
  'system/status': storyStatus,
  qualityprofiles: items(storyProfiles),
  movies: items(storyMovies),
};

/** Every endpoint the screen stories read, with data. */
export const screenRoutes: Routes = {
  ...baseRoutes,
  queue: items(storyQueue),
  'health/integrations': items(storyHealth),
  history: items(storyHistory),
  'wanted/missing': items(storyWanted),
  blocklist: items(storyBlocklist),
  'wanted/missing/episodes': items(storyWantedEpisodes),
  'wanted/missing/albums': items(storyWantedAlbums),
  jobs: items(storyJobs),
};

/** The same endpoints answering with nothing. */
export const emptyRoutes: Routes = {
  ...baseRoutes,
  queue: items([]), 'health/integrations': items(storyHealth.map((h) => ({ ...h, status: 'ok' as const, lastErrorMessage: undefined, fixHint: undefined }))),
  history: items([]), 'wanted/missing': items([]), blocklist: items([]), 'wanted/missing/episodes': items([]), 'wanted/missing/albums': items([]), jobs: items([]),
};

/** Replaces the data endpoints (not the shell's) with one fixture: `pending` or `fail(...)`. */
export function every(fixture: unknown): Routes {
  return Object.fromEntries(Object.keys(screenRoutes).map((k) => [k, k in baseRoutes && k !== 'movies' ? baseRoutes[k] : fixture]));
}

/** System › Migration: two sources named in the config, kinds in shadow and active mode, past runs. */
export const migrationRoutes: Routes = {
  ...baseRoutes,
  'migration/sources': items([
    { name: 'tv', app: 'sonarr', url: 'http://sonarr:8989', managedBy: { url: { key: 'migration.sources.tv.url', kind: 'env', name: 'LOOTARR_MIGRATION_SOURCES_TV_URL' } } },
    { name: 'movies', app: 'radarr', url: 'http://radarr:7878', managedBy: {} },
  ]),
  'migration/modes': items([
    { kind: 'tv', mode: 'shadow', managedByConfig: false },
    { kind: 'movie', mode: 'active', managedByConfig: true, managedBy: { key: 'kinds.movie.mode', kind: 'env', name: 'LOOTARR_KINDS_MOVIE_MODE' } },
    { kind: 'music', mode: 'disabled', managedByConfig: false },
  ]),
  'migration/runs': items([
    { id: 2, mode: 'apply', sources: ['movies'], status: 'done', counts: { create: 412, skip: 9 }, startedAt: at(60 * 26), finishedAt: at(60 * 26 - 4) },
    { id: 1, mode: 'plan', sources: ['tv', 'movies'], status: 'failed', counts: {}, error: 'Sonarr did not answer within 30 s', startedAt: at(60 * 27), finishedAt: at(60 * 27 - 1) },
  ]),
  'POST migration/check/source': (_url: URL, init?: RequestInit) =>
    String(init?.body).includes('"movies"')
      ? { app: 'radarr', state: 'reachable', name: 'Radarr', version: '5.14.0', supported: '4.x to 5.x' }
      : { app: 'sonarr', state: 'reachable', name: 'Sonarr', version: '4.0.20', supported: '3.x to 4.x' },
  'POST migration/check/paths': { roots: [], sources: [] },
};
