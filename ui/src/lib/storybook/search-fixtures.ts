// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Fixture data for the Search screens: releases found across indexers (one returned by two
// indexers, CJK and RTL titles, 2 000 generated rows), indexer outcomes in every state, library
// suggestions, grab decisions, title readings and the profiles they are scored against.
import type { SearchRow } from '../components/organisms/ReleaseSearchTable/ReleaseSearchTable.svelte';
import type { SourceProgress } from '../components/molecules/SourceProgressStrip/SourceProgressStrip.svelte';
import type { PickerOption } from '../components/molecules/AsyncPicker/AsyncPicker.svelte';
import type { Decision } from '../components/organisms/DecisionPanel/DecisionPanel.svelte';
import type { ProfileScore } from '../components/organisms/ProfileScoreTable/ProfileScoreTable.svelte';
import type { ProfileDoc } from '../../app/api/types';
import type { TitleReading } from '../../app/parse';

/** "Now" of the search fixtures. */
export const searchNow = Date.parse('2026-12-08T12:00:00Z');
const ago = (h: number) => new Date(searchNow - h * 3_600_000).toISOString();
const GB = 1024 ** 3;

const harbour = { key: 'harbour', name: 'Harbour Torrents' };
const geek = { key: 'nzbgeek', name: 'NZBgeek' };
const pier = { key: 'pier', name: 'Pier Public' };

export const searchRows: SearchRow[] = [
  { key: 'h:dock1080', indexers: [harbour, pier], release: { id: 'harbour:991', title: 'Dockside.2026.1080p.WEB-DL.DDP5.1.H.264-FLUX', protocol: 'torrent', size: 4.1 * GB, publishedAt: ago(5), categories: [2040], seeders: 212, peers: 18, flags: ['freeleech'] } },
  { key: 'u:dock2160', indexers: [geek], release: { id: 'nzbgeek:7781', title: 'Dockside.2026.2160p.WEB-DL.DV.HDR.DDP5.1.Atmos.H.265-FLUX', protocol: 'usenet', size: 17.8 * GB, publishedAt: ago(30), categories: [2045], seeders: 0, peers: 0 } },
  { key: 'h:dock720', indexers: [harbour], release: { id: 'harbour:992', title: 'Dockside.2026.720p.WEBRip.x264-GalaxyRG', protocol: 'torrent', size: 1.2 * GB, publishedAt: ago(52), categories: [2040], seeders: 640, peers: 77 } },
  { key: 'h:dockcjk', indexers: [pier], release: { id: 'pier:51', title: '船坞 Dockside 2026 1080p WEB-DL 中英双字 国语配音 高清版本 完整收藏版', protocol: 'torrent', size: 3.6 * GB, publishedAt: ago(70), categories: [2040], seeders: 33, peers: 4 } },
  { key: 'h:dockrtl', indexers: [pier], release: { id: 'pier:52', title: 'רציף Dockside 2026 1080p WEB-DL עם כתוביות בעברית גרסה מלאה', protocol: 'torrent', size: 3.4 * GB, publishedAt: ago(96), categories: [2040], seeders: 9, peers: 1 } },
  { key: 'u:dockremux', indexers: [geek], release: { id: 'nzbgeek:7790', title: 'Dockside.2026.1080p.BluRay.REMUX.AVC.TrueHD.7.1-FraMeSToR', protocol: 'usenet', size: 31.2 * GB, publishedAt: ago(200), categories: [2040], seeders: 0, peers: 0, flags: ['internal'] } },
];

/** 2 000 generated rows for the virtualisation story and test. */
export const manyRows: SearchRow[] = Array.from({ length: 2000 }, (_, i) => ({
  key: `g:${i}`,
  indexers: i % 7 === 0 ? [harbour, geek, pier] : [i % 2 ? harbour : geek],
  release: {
    id: `gen:${i}`, title: `Dockside.2026.${[720, 1080, 2160][i % 3]}p.WEB-DL.H.264-GRP${i}`, protocol: i % 2 ? 'torrent' : 'usenet',
    size: (1 + (i % 40)) * 0.5 * GB, publishedAt: ago(i % 500), categories: [2040], seeders: (i * 37) % 900, peers: (i * 11) % 90,
  },
}));

/** Indexer outcomes in every state and skip reason, as the strip shows them. */
export const searchSources: SourceProgress[] = [
  { id: 'harbour', name: 'Harbour Torrents', state: 'ok', count: 3, ms: 840, final: true },
  { id: 'nzbgeek', name: 'NZBgeek', state: 'ok', count: 2, ms: 1320, final: true },
  { id: 'pier', name: 'Pier Public', state: 'pending' },
  { id: 'olddock', name: 'OldDock', state: 'failed', reason: 'HTTP 503 from the indexer', final: true },
  { id: 'slowpoke', name: 'Slowpoke', state: 'timeout', reason: 'no answer within 20s', final: true },
  { id: 'quota', name: 'Quota Bay', state: 'skipped', reason: 'query limit used up', until: '2026-12-08T14:05:00Z', untilLabel: 'resets', final: true },
  { id: 'paced', name: 'Paced Feeds', state: 'skipped', reason: 'waiting out a rate limit', until: '2026-12-08T12:20:00Z', final: true },
  { id: 'off', name: 'Switched Off', state: 'skipped', reason: 'switched off', final: true },
  { id: 'books', name: 'Book Barge', state: 'skipped', reason: 'serves no movie categories', final: true },
];

/** Library items the grab dialog offers for the Dockside release; the first is named by it. */
export const suggestions: PickerOption[] = [
  { value: 'movie:42', label: 'Dockside', description: '2026 · named by the release', kind: 'movie' },
  { value: 'movie:43', label: 'Dockside Nights', description: '2019', kind: 'movie' },
  { value: 'tv:7', label: 'The Docks', description: 'TV', kind: 'tv' },
];

const release = (title: string, over: Partial<Decision['release']> = {}): Decision['release'] => ({
  title, indexer: 'Harbour Torrents, Pier Public', protocol: 'torrent', size: 4.1 * GB, publishedAt: ago(5), seeders: 212, quality: 'WEBDL-1080p', ...over,
});

/** The decision of the suggested movie: accepted. */
export const acceptedDecision: Decision = {
  release: release(searchRows[0].release.title), verdict: 'accept', score: { total: 25, formats: [{ name: 'Web', score: 25 }] }, reasons: [],
};
/** Rejected by a blocklist rule: needs a confirmation to grab anyway. */
export const confirmDecision: Decision = {
  release: release(searchRows[2].release.title, { quality: 'WEBRip-720p', size: 1.2 * GB }), verdict: 'reject', score: { total: 0, formats: [] },
  reasons: [
    { rule: 'profile.quality', category: 'preference', message: 'WEBRip-720p is below the profile cutoff WEBDL-1080p', summary: 'Below cutoff' },
    { rule: 'blocklist.release', category: 'permanent', message: 'You blocklisted this release on 2 Dec', summary: 'Blocklisted', blocklist: true },
  ],
};
/** Rejected by a safety rule: no override. */
export const refusedDecision: Decision = {
  release: release('Dockside.2026.1080p.WEB-DL.H.264-FLUX.exe', { size: 0.02 * GB }), verdict: 'reject', score: { total: 0, formats: [] },
  reasons: [{ rule: 'safety.executable', category: 'safety', message: 'The release holds an executable file', summary: 'Executable file' }],
};

const ref = (id: string, name: string, tier: number) => ({ id, name, source: id.split('-')[0], tier, rank: tier });
const fields = (raw: string, title: string, known: Record<string, unknown>) => ({ raw, title, titles: [title], ...known });

/** Title readings as the format test answers them: a video title, a UHD one and a FLAC album. */
export const titleReadings: TitleReading[] = [
  {
    title: 'Dockside.2026.1080p.WEB-DL.DDP5.1.H.264-FLUX',
    parsed: fields('Dockside.2026.1080p.WEB-DL.DDP5.1.H.264-FLUX', 'Dockside', {
      year: { value: 2026, known: true }, resolution: { value: 1080, known: true }, source: { value: 'webdl', known: true }, codec: { value: 'h264', known: true },
      audio: { value: 'ddp', known: true }, channels: { value: '5.1', known: true }, group: { value: 'FLUX', known: true },
      edition: { value: '', known: false }, version: { value: 0, known: false }, proper: false, repack: false,
    }),
    formats: [
      { key: 'web', name: 'Web', matched: true, conditions: [true] },
      { key: 'hdr', name: 'HDR', matched: false, conditions: [false] },
      { key: 'nogroup', name: 'No Group', matched: false, conditions: [false] },
    ],
    quality: ref('webdl-1080p', 'WEBDL-1080p', 1080),
  },
  {
    title: 'Dockside.2026.2160p.WEB-DL.DV.HDR.DDP5.1.Atmos.H.265-FLUX',
    parsed: fields('Dockside.2026.2160p.WEB-DL.DV.HDR.DDP5.1.Atmos.H.265-FLUX', 'Dockside', {
      year: { value: 2026, known: true }, resolution: { value: 2160, known: true }, source: { value: 'webdl', known: true }, codec: { value: 'h265', known: true },
      group: { value: 'FLUX', known: true }, atmos: true, edition: { value: '', known: false },
    }),
    formats: [
      { key: 'web', name: 'Web', matched: true, conditions: [true] },
      { key: 'hdr', name: 'HDR', matched: true, conditions: [true, true] },
      { key: 'nogroup', name: 'No Group', matched: false, conditions: [false] },
    ],
    quality: ref('webdl-2160p', 'WEBDL-2160p', 2160),
  },
  {
    title: 'Harbour Lights - Low Tide (2019) [FLAC 24bit]',
    parsed: fields('Harbour Lights - Low Tide (2019) [FLAC 24bit]', 'Harbour Lights - Low Tide', { year: { value: 2019, known: true }, group: { value: '', known: false } }),
    formats: [{ key: 'nogroup', name: 'No Group', matched: true, conditions: [true] }],
    audioQuality: ref('flac-24', 'FLAC 24bit', 24),
    music: {
      artist: 'Harbour Lights', album: 'Low Tide', year: { value: 2019, known: true }, format: { value: 'flac', known: true }, bitrate: { value: 0, known: false },
      vbr: { value: '', known: false }, bitDepth: { value: 24, known: true }, discography: false, group: { value: '', known: false },
    },
  },
];

const group = (...qualities: string[]) => ({ qualities });
/** Three video profiles and one music profile, with format scores, a reject and a minimum. */
export const profileDocs: ProfileDoc[] = [
  { key: 'hd', name: 'HD 1080p', kinds: ['movie', 'tv'], groups: [group('webrip-720p', 'webdl-720p'), group('webrip-1080p', 'webdl-1080p'), group('bluray-1080p')], cutoff: 'webdl-1080p', upgrades: true,
    formats: [{ format: 'web', score: 25 }, { format: 'hdr', score: 40 }], minFormatScore: 0, cutoffFormatScore: 0 },
  { key: 'uhd', name: 'Ultra HD', kinds: ['movie'], groups: [group('webdl-2160p'), group('bluray-2160p')], cutoff: 'bluray-2160p', upgrades: true,
    formats: [{ format: 'hdr', score: 100 }], minFormatScore: 0, cutoffFormatScore: 100 },
  { key: 'strict', name: 'Named groups only', kinds: ['movie'], groups: [group('webdl-1080p', 'webdl-2160p')], cutoff: 'webdl-1080p', upgrades: false,
    formats: [{ format: 'nogroup', score: -100, reject: true }, { format: 'web', score: 10 }], minFormatScore: 20, cutoffFormatScore: 0 },
  { key: 'lossless', name: 'Lossless', kinds: ['music'], groups: [group('flac'), group('flac-24')], cutoff: 'flac', upgrades: true,
    formats: [{ format: 'nogroup', score: -10 }], minFormatScore: 0, cutoffFormatScore: 0 },
];

/** Scores of one title in four profiles: accepted, quality outside, rejected by a format, under the minimum. */
export const profileScores: ProfileScore[] = [
  { key: 'hd', profile: 'HD 1080p', formats: [{ name: 'Web', score: 25 }, { name: 'HDR', score: 40 }], total: 65, rejected: false, belowMinimum: false, allowed: true, meetsCutoff: true },
  { key: 'uhd', profile: 'Ultra HD', formats: [], total: 0, rejected: false, belowMinimum: false, allowed: false, meetsCutoff: false },
  { key: 'strict', profile: 'Named groups only', formats: [{ name: 'No Group', score: -100 }, { name: 'Web', score: 10 }], total: -90, rejected: true, belowMinimum: true, allowed: true, meetsCutoff: false },
  { key: 'min', profile: 'Scored WEB', formats: [{ name: 'Web', score: 10 }], total: 10, rejected: false, belowMinimum: true, allowed: true, meetsCutoff: false },
];

/** Music profile scores of the FLAC album. */
export const musicScores: ProfileScore[] = [
  { key: 'lossless', profile: 'Lossless', formats: [{ name: 'No Group', score: -10 }], total: -10, rejected: false, belowMinimum: true, allowed: true, meetsCutoff: false },
  { key: 'lossy', profile: 'Standard', formats: [], total: 0, rejected: false, belowMinimum: false, allowed: false, meetsCutoff: false },
];
