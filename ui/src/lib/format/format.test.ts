// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { formatBytes, formatSpeed, formatGbPerHour, formatDuration, formatClock, formatCount, formatPercent } from './quantity';
import { formatRelative, formatUntil } from './time';
import { firstWeekday, stepPeriod } from './period';

describe('quantity formatters', () => {
  it('formats bytes in SI units', () => {
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(1530)).toBe('1.5 KB');
    expect(formatBytes(4_700_000_000)).toBe('4.7 GB');
    expect(formatBytes(123_400_000)).toBe('123 MB');
    expect(formatBytes(NaN)).toBe('—');
  });
  it('formats speed, GB/h, counts and percent', () => {
    expect(formatSpeed(2_400_000)).toBe('2.4 MB/s');
    expect(formatGbPerHour(3e9, 3600 * 2)).toBe('1.5 GB/h');
    expect(formatGbPerHour(3e9, 0)).toBe('—');
    expect(formatCount(12, 13)).toBe('12 of 13');
    expect(formatCount(5000)).toBe('5,000');
    expect(formatPercent(0.425)).toBe('43%');
    expect(formatPercent(2)).toBe('100%');
  });
  it('formats durations compactly and as clocks', () => {
    expect(formatDuration(45)).toBe('45s');
    expect(formatDuration(12 * 60 + 5)).toBe('12m');
    expect(formatDuration(3 * 3600 + 20 * 60)).toBe('3h 20m');
    expect(formatDuration(2 * 86400 + 4 * 3600)).toBe('2d 4h');
    expect(formatClock(245)).toBe('4:05');
    expect(formatClock(3729)).toBe('1:02:09');
    expect(formatClock(-3)).toBe('0:00');
  });
});

describe('formatRelative', () => {
  const now = new Date('2026-11-22T12:00:00Z');
  it('describes past and future', () => {
    expect(formatRelative(new Date('2026-11-22T11:59:50Z'), now)).toBe('just now');
    expect(formatRelative(new Date('2026-11-22T11:55:00Z'), now)).toBe('5m ago');
    expect(formatRelative(new Date('2026-11-22T15:00:00Z'), now)).toBe('in 3h');
    expect(formatRelative(new Date('2026-11-21T12:00:00Z'), now)).toBe('yesterday');
  });
});

describe('formatUntil', () => {
  const now = new Date(2026, 10, 30, 22, 10);
  it('gives the time alone today and names any other day', () => {
    expect(formatUntil(new Date(2026, 10, 30, 23, 5), now)).toBe('23:05');
    expect(formatUntil(new Date(2026, 11, 1, 0, 5), now)).toBe('tomorrow 00:05');
    expect(formatUntil(new Date(2026, 11, 2, 15, 6), now)).toBe('2 Dec 15:06');
    expect(formatUntil(new Date(2026, 10, 29, 9, 0), now)).toBe('29 Nov 09:00');
    expect(formatUntil(new Date(2027, 0, 1, 15, 6), now)).toBe('1 Jan 2027 15:06');
  });
});

describe('calendar periods', () => {
  const d = new Date(2026, 10, 22, 14, 5);
  it('steps a week, a month or the agenda span in either direction', () => {
    expect(stepPeriod('week', d, 1)).toEqual(new Date(2026, 10, 29));
    expect(stepPeriod('week', d, -1)).toEqual(new Date(2026, 10, 15));
    expect(stepPeriod('month', d, 1)).toEqual(new Date(2026, 11, 1));
    expect(stepPeriod('month', d, -1)).toEqual(new Date(2026, 9, 1));
    expect(stepPeriod('agenda', d, 1)).toEqual(new Date(2026, 11, 6));
    expect(stepPeriod('agenda', d, -1, 7)).toEqual(new Date(2026, 10, 15));
  });

  it('takes the first weekday from the locale, Monday when it is unknown', () => {
    expect(firstWeekday('en-GB')).toBe(1);
    expect(firstWeekday('en-US')).toBe(0);
    expect(firstWeekday('ar-EG')).toBe(6);
    expect(firstWeekday('not a locale')).toBe(1);
    expect(firstWeekday(undefined)).toBeGreaterThanOrEqual(0);
  });

  it('reads the week from older and newer locale data, Monday when there is none', () => {
    const withLocale = (Locale: unknown) => vi.stubGlobal('Intl', Object.assign(Object.create(Intl), { Locale }));
    try {
      withLocale(class { weekInfo = { firstDay: 7 }; });
      expect(firstWeekday('x')).toBe(0);
      withLocale(class { getWeekInfo = () => ({ firstDay: 6 }); weekInfo = { firstDay: 1 }; });
      expect(firstWeekday('x')).toBe(6);
      withLocale(class {});
      expect(firstWeekday('x')).toBe(1);
      withLocale(class { constructor(public tag: string) { if (tag !== 'en-GB') throw new RangeError(tag); } weekInfo = { firstDay: 5 }; });
      vi.stubGlobal('navigator', {});
      expect(firstWeekday()).toBe(5);
      expect(firstWeekday('')).toBe(1);
    } finally {
      vi.unstubAllGlobals();
    }
  });
});
