// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Wanted › Calendar: the URL state (view, first day, kinds), the window each view asks for, the
// mapping from calendar entries to the Calendar organism's events, the keys and the feed address. Pure.
import type { CalendarEvent, CalendarView } from '../lib/components/organisms/Calendar/Calendar.svelte';
import { addDays, isoDay, monthGrid, startOfDay, startOfWeek } from '../lib/format/calendar';
import type { CalendarEntry, CalendarStatus } from './api/types';

export type CalendarKind = 'tv' | 'movie';
export interface CalendarState { view: CalendarView; date: Date; kinds: CalendarKind[] }

const views: CalendarView[] = ['week', 'month', 'agenda'];
export const AGENDA_DAYS = 14;

/** The state in `?view=&from=&kinds=`; defaults: week (agenda on a narrow screen), today, every enabled kind. */
export function calendarFromParams(p: URLSearchParams, o: { enabled: readonly CalendarKind[]; narrow: boolean; today: Date }): CalendarState {
  const v = p.get('view') as CalendarView;
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(p.get('from') ?? '');
  const asked = (p.get('kinds') ?? '').split(',').filter((k): k is CalendarKind => o.enabled.includes(k as CalendarKind));
  return {
    view: views.includes(v) ? v : o.narrow ? 'agenda' : 'week',
    date: m ? new Date(+m[1], +m[2] - 1, +m[3]) : startOfDay(o.today),
    kinds: asked.length ? asked : [...o.enabled],
  };
}

export function calendarToParams(s: CalendarState, enabled: readonly CalendarKind[]): URLSearchParams {
  const p = new URLSearchParams({ view: s.view, from: isoDay(s.date) });
  if (enabled.some((k) => !s.kinds.includes(k))) p.set('kinds', s.kinds.join(','));
  return p;
}

export interface CalendarWindow { from: Date; to: Date }

/** The local days a view shows: the week from the first weekday, the month grid, or the agenda's days. */
export function windowOf(view: CalendarView, date: Date, weekStartsOn: number): CalendarWindow {
  if (view === 'week') {
    const from = startOfWeek(date, weekStartsOn);
    return { from, to: addDays(from, 7) };
  }
  if (view === 'month') {
    const grid = monthGrid(date, weekStartsOn);
    return { from: grid[0], to: addDays(grid[grid.length - 1], 1) };
  }
  const from = startOfDay(date);
  return { from, to: addDays(from, AGENDA_DAYS) };
}

const utcMidnight = (d: Date) => Date.UTC(d.getFullYear(), d.getMonth(), d.getDate());

/** The server window: all-day releases sit at UTC midnight, so it starts and ends at the wider of the two midnights. */
export function queryOf(w: CalendarWindow): { from: string; to: string } {
  return {
    from: new Date(Math.min(w.from.getTime(), utcMidnight(w.from))).toISOString(),
    to: new Date(Math.max(w.to.getTime(), utcMidnight(w.to))).toISOString(),
  };
}

const statuses: Record<CalendarStatus, string> = { wanted: 'missing', queued: 'queued', has_file: 'cutoff-met', not_available: 'not-available' };
const releaseNames: Partial<Record<CalendarEntry['dateType'], string>> = { inCinemas: 'In cinemas', digital: 'Digital release', physical: 'Physical release' };

/** The organism's events: item-status vocabulary; an all-day release on its UTC date, in local time. */
export function toEvents(entries: CalendarEntry[]): (CalendarEvent & { entry: CalendarEntry })[] {
  return entries.map((e) => {
    const t = new Date(e.at);
    return {
      id: e.id, title: e.title, kind: e.kind, allDay: e.allDay, entry: e,
      at: e.allDay ? new Date(t.getUTCFullYear(), t.getUTCMonth(), t.getUTCDate()) : t,
      detail: releaseNames[e.dateType] ?? e.detail,
      status: { family: 'item', value: statuses[e.status] },
    };
  });
}

/** Where an entry opens: the movie, or the episode's series. */
export const entryPath = (e: CalendarEntry) => (e.kind === 'movie' ? `/library/movies/${e.item.id}` : `/library/tv/${e.parent?.id ?? e.item.id}`);

export type KeyAction = 'today' | 'prev' | 'next';
const keys: Record<string, KeyAction> = { t: 'today', ArrowLeft: 'prev', ArrowRight: 'next' };

function typing(t: EventTarget | null): boolean {
  const el = t as HTMLElement | null;
  return !!el?.tagName && (/^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName) || !!el.closest('[contenteditable]:not([contenteditable="false"])'));
}

/** `t` goes to today, ← and → step; not with modifiers, nor while typing in a field. */
export function keyAction(e: KeyboardEvent): KeyAction | undefined {
  if (e.ctrlKey || e.metaKey || e.altKey || typing(e.target)) return undefined;
  return keys[e.key];
}

/** The subscription address under the app's base path, with the read-only key in the query. */
export const feedUrl = (base: string, key: string) => new URL(`feed/calendar.ics?apikey=${encodeURIComponent(key)}`, base).href;
