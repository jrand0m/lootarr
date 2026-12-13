// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { calendarFromParams, calendarToParams, entryPath, feedUrl, keyAction, queryOf, toEvents, windowOf } from './calendar';
import type { CalendarEntry } from './api/types';

const today = new Date(2026, 11, 9, 15, 30); // Wednesday
const day = (y: number, m: number, d: number) => new Date(y, m, d);
const days = (w: { from: Date; to: Date }) => Math.round((w.to.getTime() - w.from.getTime()) / 86_400_000);

describe('calendar URL state', () => {
  const o = { enabled: ['tv', 'movie'] as const, narrow: false, today };
  it('defaults to this week, every enabled kind, and the agenda on a phone', () => {
    expect(calendarFromParams(new URLSearchParams(), { ...o, enabled: ['tv', 'movie'] })).toEqual({ view: 'week', date: day(2026, 11, 9), kinds: ['tv', 'movie'] });
    expect(calendarFromParams(new URLSearchParams(), { ...o, enabled: ['tv'], narrow: true })).toEqual({ view: 'agenda', date: day(2026, 11, 9), kinds: ['tv'] });
  });

  it('reads view, day and kinds, and ignores what it does not know', () => {
    const p = new URLSearchParams('view=month&from=2026-12-20&kinds=movie,music');
    expect(calendarFromParams(p, { ...o, enabled: ['tv', 'movie'] })).toEqual({ view: 'month', date: day(2026, 11, 20), kinds: ['movie'] });
    const bad = new URLSearchParams('view=year&from=soon&kinds=book');
    expect(calendarFromParams(bad, { ...o, enabled: ['tv', 'movie'] })).toEqual({ view: 'week', date: day(2026, 11, 9), kinds: ['tv', 'movie'] });
  });

  it('writes the state back, leaving out all-kinds', () => {
    const p = calendarToParams({ view: 'agenda', date: day(2026, 11, 20), kinds: ['tv', 'movie'] }, ['tv', 'movie']);
    expect(p.toString()).toBe('view=agenda&from=2026-12-20');
    expect(calendarToParams({ view: 'week', date: day(2026, 11, 1), kinds: ['movie'] }, ['tv', 'movie']).get('kinds')).toBe('movie');
  });
});

describe('windowOf', () => {
  it('covers the week from the first weekday, the month grid, or 14 agenda days, never over 62 days', () => {
    const w = windowOf('week', today, 1);
    expect(w.from).toEqual(day(2026, 11, 7));
    expect(days(w)).toBe(7);
    expect(windowOf('week', today, 0).from).toEqual(day(2026, 11, 6));
    const m = windowOf('month', today, 1);
    expect(m.from).toEqual(day(2026, 10, 30));
    expect(days(m) % 7).toBe(0);
    expect(days(m)).toBeLessThanOrEqual(42);
    const a = windowOf('agenda', today, 1);
    expect(a.from).toEqual(day(2026, 11, 9));
    expect(days(a)).toBe(14);
  });

  it('asks the server from the earlier and to the later of local and UTC midnight', () => {
    const w = windowOf('week', today, 1);
    const q = queryOf(w);
    expect(Date.parse(q.from)).toBeLessThanOrEqual(Math.min(w.from.getTime(), Date.UTC(2026, 11, 7)));
    expect(Date.parse(q.to)).toBeGreaterThanOrEqual(Math.max(w.to.getTime(), Date.UTC(2026, 11, 14)));
    expect(Date.parse(q.to) - Date.parse(q.from)).toBeLessThanOrEqual(62 * 86_400_000);
  });
});

describe('toEvents', () => {
  const base: CalendarEntry = {
    id: 'episode-9', kind: 'tv', item: { kind: 'tv', id: 9 }, parent: { id: 3, title: 'The Long Haul' }, title: 'The Long Haul',
    detail: 'S02E05 · Crossing', at: '2026-12-09T21:00:00Z', allDay: false, dateType: 'airs', status: 'wanted',
  };
  it('maps statuses to the item vocabulary and keeps kind, title and detail', () => {
    const vocab = (s: CalendarEntry['status']) => toEvents([{ ...base, status: s }])[0].status;
    expect(vocab('wanted')).toEqual({ family: 'item', value: 'missing' });
    expect(vocab('queued')).toEqual({ family: 'item', value: 'queued' });
    expect(vocab('has_file')).toEqual({ family: 'item', value: 'cutoff-met' });
    expect(vocab('not_available')).toEqual({ family: 'item', value: 'not-available' });
    expect(toEvents([base])[0]).toMatchObject({ id: 'episode-9', kind: 'tv', title: 'The Long Haul', detail: 'S02E05 · Crossing', allDay: false });
    expect((toEvents([base])[0].at as Date).getTime()).toBe(Date.parse(base.at));
  });

  it('puts an all-day release on its UTC date in the browser zone, and names the release', () => {
    const movie: CalendarEntry = { ...base, id: 'movie-4-digital', kind: 'movie', item: { kind: 'movie', id: 4 }, parent: undefined, title: 'Quay Lights',
      detail: '', at: '2026-12-11T00:00:00Z', allDay: true, dateType: 'digital' };
    const [e] = toEvents([movie]);
    expect(e.at).toEqual(day(2026, 11, 11));
    expect(e.allDay).toBe(true);
    expect(e.detail).toBe('Digital release');
    expect(toEvents([{ ...movie, dateType: 'inCinemas' }])[0].detail).toBe('In cinemas');
    expect(toEvents([{ ...movie, dateType: 'physical' }])[0].detail).toBe('Physical release');
  });
});

describe('entryPath', () => {
  it('opens the movie, the episode series, or the episode item without a series', () => {
    const tv: CalendarEntry = { id: 'episode-9', kind: 'tv', item: { kind: 'tv', id: 9 }, parent: { id: 3, title: 'S' }, title: 'S', detail: '',
      at: '2026-12-09T21:00:00Z', allDay: false, dateType: 'airs', status: 'wanted' };
    expect(entryPath(tv)).toBe('/library/tv/3');
    expect(entryPath({ ...tv, parent: undefined })).toBe('/library/tv/9');
    expect(entryPath({ ...tv, kind: 'movie', item: { kind: 'movie', id: 4 } })).toBe('/library/movies/4');
  });
});

describe('keyAction', () => {
  const key = (k: string, extra: Partial<KeyboardEvent> = {}, target: Element = document.body) =>
    keyAction({ key: k, ctrlKey: false, metaKey: false, altKey: false, target, ...extra } as unknown as KeyboardEvent);
  it('maps t, ← and → to today, back and forward', () => {
    expect(key('t')).toBe('today');
    expect(key('ArrowLeft')).toBe('prev');
    expect(key('ArrowRight')).toBe('next');
    expect(key('x')).toBeUndefined();
    expect(keyAction({ key: 't', ctrlKey: false, metaKey: false, altKey: false, target: null } as unknown as KeyboardEvent)).toBe('today');
  });

  it('ignores keys with modifiers or typed into a field', () => {
    expect(key('t', { metaKey: true })).toBeUndefined();
    expect(key('ArrowLeft', { altKey: true })).toBeUndefined();
    expect(key('t', { ctrlKey: true })).toBeUndefined();
    expect(key('t', {}, document.createElement('input'))).toBeUndefined();
    expect(key('t', {}, document.createElement('textarea'))).toBeUndefined();
    expect(key('t', {}, document.createElement('select'))).toBeUndefined();
    const editable = document.createElement('div');
    editable.setAttribute('contenteditable', 'true');
    expect(key('t', {}, editable)).toBeUndefined();
  });
});

describe('feedUrl', () => {
  it('builds the feed address from the document base with the key in the query', () => {
    expect(feedUrl('https://media.example/lootarr/', 'ro key')).toBe('https://media.example/lootarr/feed/calendar.ics?apikey=ro%20key');
    expect(feedUrl('https://media.example/lootarr/index.html#/wanted/calendar', 'k')).toBe('https://media.example/lootarr/feed/calendar.ics?apikey=k');
  });
});
