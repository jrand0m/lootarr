// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Relative and absolute timestamps. Pure: callers pass `now`.

import { addDays, sameDay } from './calendar';

const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 31536000], ['month', 2592000], ['week', 604800], ['day', 86400], ['hour', 3600], ['minute', 60],
];
const rtf = new Intl.RelativeTimeFormat('en', { numeric: 'auto', style: 'narrow' });

/** "just now", "5 min. ago", "in 3 hr.", "yesterday". */
export function formatRelative(date: Date, now: Date): string {
  const diff = (date.getTime() - now.getTime()) / 1000;
  const abs = Math.abs(diff);
  if (abs < 45) return 'just now';
  for (const [unit, secs] of UNITS) {
    if (abs >= secs || unit === 'minute') return rtf.format(Math.round(diff / secs), unit);
  }
  return 'just now';
}

const abs = new Intl.DateTimeFormat('en-GB', {
  year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false,
});
/** "22 Nov 2026, 14:05" in the browser's time zone. */
export function formatAbsolute(date: Date): string {
  return abs.format(date);
}

export function toDate(value: Date | string | number): Date {
  return value instanceof Date ? value : new Date(value);
}

const clock = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', hour12: false });
const day = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' });
/** Axis label: "14:00" for spans under two days, "22 Nov" beyond. */
export function formatAxisTime(date: Date, spanSeconds: number): string {
  return spanSeconds < 2 * 86400 ? clock.format(date) : day.format(date);
}
/** Time of day: "14:05" in the browser's time zone. */
export function formatTimeOfDay(date: Date): string {
  return clock.format(date);
}
/** Compact stamp for chart tooltips: "22 Nov, 14:00". */
export function formatShortStamp(date: Date): string {
  return `${day.format(date)}, ${clock.format(date)}`;
}

const dayMonthYear = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: 'numeric' });
/** When a wait ends: "14:05" today, "tomorrow 14:05", "2 Dec 14:05", "1 Jan 2027 14:05" in another year. */
export function formatUntil(date: Date, now: Date): string {
  const at = clock.format(date);
  if (sameDay(date, now)) return at;
  if (sameDay(date, addDays(now, 1))) return `tomorrow ${at}`;
  const dayFormat = date.getFullYear() === now.getFullYear() ? day : dayMonthYear;
  return `${dayFormat.format(date)} ${at}`;
}
