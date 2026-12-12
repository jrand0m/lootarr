// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Fixtures for the Wanted › Cutoff unmet and Wanted › Calendar page stories. Fictional titles.
import type { CalendarEvent } from '../components/organisms/Calendar/Calendar.svelte';
import type { MediaKind } from '../tokens';
import { NOW } from './fixtures';

const hour = 3_600_000;

export interface CutoffRow {
  id: string;
  kind: MediaKind;
  title: string;
  parent?: string;
  profile: string;
  current: { quality: string; score: number };
  cutoff: { quality: string; score: number };
  lastSearched?: number;
  lastResult: string;
}

const titles = ['Quay Lights', 'Grey Manifest', 'Dockside', 'Salt Road', 'Harbour Watch', 'Iron Tide', 'Low Water', 'Pilot Signal'];
const steps: [string, number, string, number][] = [
  ['HDTV-720p', 0, 'WEBDL-1080p', 0], ['WEBDL-1080p', 10, 'WEBDL-1080p', 100], ['DVD', -5, 'Bluray-1080p', 50], ['WEBRip-720p', 0, 'Bluray-2160p', 0],
];
const results = ['12 found, 0 accepted', 'Never searched', 'Grabbed Grey.Manifest.2025.1080p.WEB-DL', '3 found, 0 accepted'];

/** 36 items below their cutoff: one more than a backlog run of 30, so "Search all" asks first. */
export const cutoffRows: CutoffRow[] = Array.from({ length: 36 }, (_, i) => {
  const [cq, cs, gq, gs] = steps[i % steps.length];
  const tv = i % 3 === 0;
  return {
    id: `c${i}`, kind: tv ? 'tv' : 'movie', title: tv ? `S01E0${(i % 9) + 1}` : titles[i % titles.length], parent: tv ? 'The Long Haul' : undefined,
    profile: i % 4 === 0 ? 'UHD' : 'HD', current: { quality: cq, score: cs }, cutoff: { quality: gq, score: gs },
    lastSearched: i % 4 === 1 ? undefined : NOW - ((i * 3) % 20 + 1) * hour, lastResult: results[i % results.length],
  };
});

export const cutoffBacklog = { perRun: 30, intervalSeconds: 3600 };

const at = (day: number, h: number, m = 0) => new Date(2026, 10, day, h, m);
const date = (day: number) => new Date(2026, 10, day);

/** Episodes and releases around Sunday 22 November 2026. */
export const calendarEvents: CalendarEvent[] = [
  { id: 'episode-1', title: 'The Long Haul', detail: 'S02E03 · Customs', kind: 'tv', at: at(16, 21), status: { family: 'item', value: 'cutoff-met' } },
  { id: 'movie-2-digital', title: 'Quay Lights', detail: 'Digital release', kind: 'movie', at: date(17), allDay: true, status: { family: 'item', value: 'missing' } },
  { id: 'episode-3', title: 'Night Shift', detail: 'S05E10 · Berth', kind: 'tv', at: at(18, 22), status: { family: 'item', value: 'queued' } },
  { id: 'movie-4-inCinemas', title: 'Grey Manifest', detail: 'In cinemas', kind: 'movie', at: date(20), allDay: true, status: { family: 'item', value: 'not-available' } },
  { id: 'episode-5', title: 'The Long Haul', detail: 'S02E04 · Low Tide', kind: 'tv', at: at(23, 21), status: { family: 'item', value: 'not-available' } },
  { id: 'episode-6', title: 'Harbour Watch', detail: 'S01E02 · Fog', kind: 'tv', at: at(24, 20), status: { family: 'item', value: 'not-available' } },
  { id: 'movie-7-physical', title: 'Dockside', detail: 'Physical release', kind: 'movie', at: date(26), allDay: true, status: { family: 'item', value: 'not-available' } },
];

/** A whole season released on one day. */
export const seasonDrop: CalendarEvent[] = Array.from({ length: 8 }, (_, i) => ({
  id: `drop-${i}`, title: 'Iron Tide', detail: `S03E0${i + 1}`, kind: 'tv', at: at(27, 8), status: { family: 'item', value: 'not-available' },
}));
