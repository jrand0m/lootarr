// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { addErrors, authorRatio, authorSummary, importReason, isbn, partLabel, seriesGroups, unitItemStatus, unitSummary, workOrder } from './books';
import type { BookUnitView } from './api/types';

const unit = (u: Partial<BookUnitView>): BookUnitView => ({ unitId: 1, format: 'ebook', wanted: true, monitored: true, status: 'missing', ...u });
const work = (id: number, firstYear: number, title: string, seriesPosition = '') => ({ id, firstYear, title, sortTitle: '', seriesPosition });

describe('book helpers', () => {
  it('maps unit states onto the shared item status and tells what a unit holds', () => {
    expect(unitItemStatus(unit({ status: 'have' }))).toBe('cutoff-met');
    expect(unitItemStatus(unit({ status: 'cutoff_unmet' }))).toBe('cutoff-unmet');
    expect(unitItemStatus(unit({ status: 'unreleased' }))).toBe('not-available');
    expect(unitItemStatus(unit({ status: 'not_wanted' }))).toBe('unmonitored');
    expect(unitItemStatus(unit({}))).toBe('missing');
    expect(unitItemStatus(undefined)).toBe('unmonitored');
    expect(unitSummary(unit({ status: 'have', quality: 'EPUB' }))).toBe('Ebook · EPUB');
    expect(unitSummary(unit({ format: 'audiobook', status: 'cutoff_unmet', quality: 'MP3', parts: 30 }))).toBe('Audiobook · MP3, 30 parts');
    expect(unitSummary(unit({ status: 'have', quality: 'MP3', parts: 1 }))).toBe('Ebook · MP3');
    expect(unitSummary(unit({ status: 'unreleased' }))).toBe('Ebook · not out yet');
    expect(unitSummary(unit({ wanted: false, status: 'not_wanted' }))).toBe('Ebook · not wanted');
    expect(unitSummary(unit({}))).toBe('Ebook · wanted');
  });

  it('orders works by year, undated last, then title', () => {
    const list = [work(1, 0, 'Zeta'), work(2, 2004, 'Salt'), work(3, 2001, 'Glass'), work(4, 2001, 'Amber')];
    expect(list.sort(workOrder).map((w) => w.title)).toEqual(['Amber', 'Glass', 'Salt', 'Zeta']);
    expect(workOrder(work(1, 0, 'A'), work(2, 2001, 'B'))).toBe(1);
    expect(workOrder({ ...work(1, 2001, 'The Zeta'), sortTitle: 'Alpha' }, work(2, 2001, 'Beta'))).toBeLessThan(0);
  });

  it('groups works by series in position order with standalone works last', () => {
    const ws = [work(1, 2003, 'Third', '3'), work(2, 2001, 'First', '1'), work(3, 2002, 'Loose'), work(4, 2005, 'Unnumbered')];
    const g = seriesGroups(ws, [{ name: 'Rivers', workIds: [1, 2, 4] }, { name: 'Gone', workIds: [99] }]);
    expect(g.map((x) => [x.name, x.works.map((w) => w.title)])).toEqual([['Rivers', ['First', 'Third', 'Unnumbered']], ['Standalone', ['Loose']]]);
    expect(seriesGroups([ws[1]], [{ name: 'Rivers', workIds: [2] }])).toHaveLength(1);
    const late = [work(1, 2005, 'Prequel', '1'), work(2, 2001, 'Sequel', '2')];
    expect(seriesGroups(late, [{ name: 'Rivers', workIds: [2, 1] }])[0].works.map((w) => w.title)).toEqual(['Prequel', 'Sequel']);
  });

  it('summarises an author per wanted format', () => {
    const row = { ebook: { wanted: 3, have: 2 }, audiobook: { wanted: 1, have: 1 } };
    expect(authorSummary(row)).toBe('2/3 ebooks · 1/1 audiobook');
    expect(authorSummary({ ebook: { wanted: 0, have: 0 }, audiobook: { wanted: 0, have: 0 } })).toBe('Nothing wanted');
    expect(authorSummary({ ebook: { wanted: 2, have: 0 }, audiobook: { wanted: 0, have: 1 } })).toBe('0/2 ebooks · 1/0 audiobooks');
    expect(authorRatio(row)).toBe(0.75);
    expect(authorRatio({ ebook: { wanted: 0, have: 0 }, audiobook: { wanted: 0, have: 0 } })).toBe(1);
  });

  it('checks the add form', () => {
    const ok = { formats: ['ebook' as const], rootFolder: '/books', ebookProfile: 'ebook', audiobookProfile: '', metadataProfile: 'standard' };
    expect(addErrors(ok)).toEqual({});
    expect(Object.keys(addErrors({ ...ok, formats: [], rootFolder: ' ', metadataProfile: '' }))).toEqual(['formats', 'rootFolder', 'metadataProfile']);
    expect(Object.keys(addErrors({ ...ok, formats: ['ebook', 'audiobook'], ebookProfile: '' }))).toEqual(['ebookProfile', 'audiobookProfile']);
  });

  it('recognises ISBNs', () => {
    expect(isbn('978-0-306-40615-7')).toBe('9780306406157');
    expect(isbn('isbn:0306406152')).toBe('9780306406157');
    expect(isbn('080442957X')).toBe('9780804429573');
    expect(isbn('9780306406158')).toBe('');
    expect(isbn('0306406153')).toBe('');
    expect(isbn('glass rivers')).toBe('');
  });

  it('names parts and import reasons', () => {
    expect(partLabel(0, 1)).toBe('Single file');
    expect(partLabel(3, 30)).toBe('Part 03 of 30');
    expect(partLabel(7, 120)).toBe('Part 007 of 120');
    const p = { work: { title: 'Glass Rivers' }, unit: { format: 'audiobook' as const } } as Parameters<typeof importReason>[0];
    expect(importReason({ ...p, reason: 'low-confidence' })).toContain('too loosely');
    expect(importReason({ ...p, reason: 'different-book' })).toContain('another book');
    expect(importReason({ ...p, reason: 'no-files' })).toBe('The download holds no audiobook files for Glass Rivers (audiobook).');
    expect(importReason({ ...p, reason: 'owner' })).toContain('your choice');
  });
});
