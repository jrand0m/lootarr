// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect } from 'vitest';
import type { Suggestion, UnmappedEntry, UnmappedSummary } from './api/types';
import {
  adoptSummary, batches, candidate, confidenceOf, describeList, emptyCopy, groupRows, ignoreSummary, itemHref, occupiedConfirm, occupiedIds,
  confidenceOptions, parseRefs, pickerOptions, refsKey, scanAge,
} from './unmapped';

const now = new Date('2026-11-22T14:05:00Z');
const sug = (o: Partial<Suggestion> = {}): Suggestion => ({ items: [{ ref: { kind: 'movie', id: 12 }, title: 'Dockside' }], label: 'Dockside (2026)', confidence: 'high', reasons: ['title and year match'], hasFile: false, ...o });
const entry = (id: number, root: string, folder: string, o: Partial<UnmappedEntry> = {}): UnmappedEntry => ({
  id, root, kind: 'movie', path: `${root}/${folder}/f${id}.mkv`, folder, size: 1, modifiedAt: '', firstSeen: '', lastSeen: '', suggestions: [sug()],
  ignored: false, available: true, ...o,
});
const summary = (o: Partial<UnmappedSummary> = {}): UnmappedSummary => ({
  count: 37, ignored: 4, byConfidence: { high: 20, medium: 9, low: 3, none: 5 }, lastScan: { at: '2026-11-22T12:05:00Z', tookMs: 2140, result: 'ok' },
  scanning: false, roots: [{ path: '/m', kind: 'movie', available: true, count: 30 }, { path: '/tv', kind: 'tv', available: true, count: 5 }, { path: '/mu', kind: 'music', available: false, count: 2 }], ...o,
});

describe('unmapped helpers', () => {
  it('groups rows by root and folder, in first-seen order, with counts', () => {
    const rows = groupRows([entry(1, '/m', 'A'), entry(2, '/tv', 'A'), entry(3, '/m', 'A'), entry(4, '/m', '')]);
    expect(rows.map((r) => r.id)).toEqual([1, 3, 2, 4]);
    expect(rows.map((r) => [r.groupStart, r.groupSize])).toEqual([[true, 2], [false, 2], [true, 1], [true, 1]]);
    expect(rows[3].group).toBe('/m');
    expect(rows[0].group).toBe('/m/A');
  });

  it('reads the top confidence, none without a suggestion', () => {
    expect(confidenceOf(entry(1, '/m', 'A'))).toBe('high');
    expect(confidenceOf(entry(1, '/m', 'A', { suggestions: null }))).toBe('none');
    expect(confidenceOf(entry(1, '/m', 'A', { suggestions: [] }))).toBe('none');
    expect(confidenceOf(entry(1, '/m', 'A', { suggestions: [sug({ confidence: '' })] }))).toBe('none');
  });

  it('describes the list and how long ago the last scan ran', () => {
    expect(describeList(summary(), now)).toBe('37 files in 3 root folders · last scan 2 h ago');
    expect(describeList(summary({ count: 1, roots: [summary().roots[0]], lastScan: null }), now)).toBe('1 file in 1 root folder · not scanned yet');
    expect(describeList(undefined, now)).toBeUndefined();
    expect(scanAge('2026-11-22T14:04:40Z', now)).toBe('just now');
    expect(scanAge('2026-11-22T13:50:00Z', now)).toBe('15 min ago');
    expect(scanAge('2026-11-19T14:05:00Z', now)).toBe('3 d ago');
  });

  it('words the empty list by whether a scan ran', () => {
    expect(emptyCopy(summary({ lastScan: null })).title).toBe('Not scanned yet');
    expect(emptyCopy(summary()).title).toBe('Every file in your root folders belongs to an item.');
    expect(emptyCopy(undefined).title).toBe('Not scanned yet');
  });

  it('splits bulk actions into batches of 100', () => {
    const ids = Array.from({ length: 250 }, (_, i) => i);
    expect(batches(ids).map((b) => b.length)).toEqual([100, 100, 50]);
    expect(batches([])).toEqual([]);
    expect(batches([1, 2, 3], 2)).toEqual([[1, 2], [3]]);
  });

  it('sums up an adoption, collects files whose items already have one', () => {
    const res = [
      { id: 1, outcome: 'adopted' as const }, { id: 2, outcome: 'adopted' as const }, { id: 3, outcome: 'occupied' as const, current: ['/m/x.mkv'] },
      { id: 4, outcome: 'state-changed' as const }, { id: 5, outcome: 'failed' as const, message: 'disk full' },
    ];
    expect(adoptSummary(res)).toEqual({ message: 'Adopted 2 files', detail: '2 stayed: changed on disk since the scan; disk full.', tone: 'warn' });
    expect(occupiedIds(res)).toEqual([3]);
    expect(occupiedConfirm(1)).toBe('1 item already has a file. Its current file moves to the recycle area.');
    expect(occupiedConfirm(3)).toBe('3 items already have a file. Their current files move to the recycle area.');
    expect(adoptSummary([{ id: 1, outcome: 'would-adopt' }, { id: 2, outcome: 'would-adopt' }])).toEqual({
      message: 'Would adopt 2 files', detail: 'Shadow mode: nothing changed.', tone: 'info' });
    expect(adoptSummary([{ id: 1, outcome: 'adopted' }])).toEqual({ message: 'Adopted 1 file', detail: undefined, tone: 'ok' });
    expect(adoptSummary([{ id: 1, outcome: 'no-suggestion' }, { id: 2, outcome: 'kind-inactive' }])).toEqual({
      message: 'Adopted 0 files', detail: '2 stayed: no item picked; media kind is off.', tone: 'error' });
    expect(adoptSummary([{ id: 3, outcome: 'occupied' }])).toEqual({ message: 'Adopted 0 files', detail: undefined, tone: 'info' });
  });

  it('sums up ignoring', () => {
    expect(ignoreSummary([{ id: 1, ignored: true }, { id: 2, ignored: true }], true)).toBe('Ignored 2 files');
    expect(ignoreSummary([{ id: 1, ignored: false }], false)).toBe('1 file is listed again');
  });

  it('turns suggestions into match candidates and picker options', () => {
    expect(itemHref({ kind: 'movie', id: 12 })).toBe('#/library/movies/12');
    expect(itemHref({ kind: 'tv', id: 3, variant: 'series' })).toBe('#/library/tv/3');
    expect(itemHref({ kind: 'music', id: 4, variant: 'album' })).toBe('#/library/music/albums/4');
    expect(itemHref({ kind: 'music', id: 4, variant: 'artist' })).toBe('#/library/music/4');
    expect(itemHref({ kind: 'tv', id: 99 })).toBeUndefined();
    expect(candidate(sug({ confidence: '', reasons: null, hasFile: true }), 'movie')).toEqual({
      label: 'Dockside (2026)', href: '#/library/movies/12', kind: 'movie', confidence: 'none', reasons: [], hasFile: true });
    const eps = sug({ items: [{ ref: { kind: 'tv', id: 7 }, title: 'S01E01' }, { ref: { kind: 'tv', id: 8 }, title: 'S01E02' }], label: 'Show · S01E01–E02' });
    expect(candidate(eps, 'tv').href).toBeUndefined();
    expect(refsKey(eps.items)).toBe('tv:7,tv:8');
    expect(pickerOptions([sug(), eps])).toEqual([
      { value: 'movie:12', label: 'Dockside (2026)', description: 'High', kind: 'movie' },
      { value: 'tv:7,tv:8', label: 'Show · S01E01–E02', description: 'High', kind: 'tv' },
    ]);
    expect(pickerOptions([sug({ confidence: '' })])[0].description).toBe('Library match');
  });

  it('counts the confidence facet from the summary', () => {
    expect(confidenceOptions(summary())).toEqual([
      { value: 'high', label: 'High', count: 20 }, { value: 'medium', label: 'Medium', count: 9 },
      { value: 'low', label: 'Low', count: 3 }, { value: 'none', label: 'No match', count: 5 },
    ]);
    expect(confidenceOptions(undefined)[0]).toEqual({ value: 'high', label: 'High', count: undefined });
  });

  it('reads item refs back from a picked option', () => {
    expect(parseRefs('tv:7,tv:8')).toEqual([{ kind: 'tv', id: 7 }, { kind: 'tv', id: 8 }]);
    expect(parseRefs('movie:12')).toEqual([{ kind: 'movie', id: 12 }]);
    expect(parseRefs('')).toEqual([]);
  });
  it('reads edges: scan ages at each boundary, other music variants, targets without items or a known confidence', () => {
    expect(scanAge('2026-11-22T14:04:00Z', now)).toBe('1 min ago');
    expect(scanAge('2026-11-22T13:05:00Z', now)).toBe('1 h ago');
    expect(scanAge('2026-11-21T14:05:00Z', now)).toBe('1 d ago');
    expect(itemHref({ kind: 'music', id: 4, variant: 'track' })).toBeUndefined();
    expect(itemHref({ kind: 'tv', id: 4, variant: 'artist' })).toBeUndefined();
    expect(pickerOptions([sug({ items: [], confidence: 'odd' as never })])).toEqual([{ value: '', label: 'Dockside (2026)', kind: undefined, description: 'odd' }]);
    expect(candidate(sug({ reasons: ['x'] }), 'movie').reasons).toEqual(['x']);
  });
});
