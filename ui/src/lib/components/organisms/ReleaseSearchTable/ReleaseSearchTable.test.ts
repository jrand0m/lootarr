// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render } from '@testing-library/svelte';
import ReleaseSearchTable, { sortRows, type SearchRow } from './ReleaseSearchTable.svelte';
import { manyRows, searchRows } from '../../../storybook/search-fixtures';

const at = (c: HTMLElement, i: number) => c.querySelector<HTMLElement>(`[data-index="${i}"]`)!;
const menu = (row: HTMLElement) => [...row.querySelectorAll<HTMLButtonElement>('[role="group"] li button')];
const label = (b: HTMLElement) => b.querySelector('.label')!.textContent!.trim();

describe('ReleaseSearchTable', () => {
  it('names the first indexer and counts the others, all of them on hover', () => {
    const { container } = render(ReleaseSearchTable, { rows: searchRows, mode: 'table' });
    const merged = searchRows.findIndex((r) => r.indexers.length > 1);
    const cell = at(container, merged).querySelector('.ix')!;
    expect(cell.querySelector('[data-all]')!.textContent!.replace(/\s+/g, ' ').trim()).toBe(`${searchRows[merged].indexers[0].name} +${searchRows[merged].indexers.length - 1}`);
    expect(cell.querySelector('[data-all]')!.getAttribute('data-all')).toBe(searchRows[merged].indexers.map((x) => x.name).join(', '));
  });

  it('keeps the full title for a title cut short', () => {
    const { container } = render(ReleaseSearchTable, { rows: searchRows, mode: 'table' });
    const t = at(container, 0).querySelector('.title')!;
    expect(t.getAttribute('title')).toBe(searchRows[0].release.title);
  });

  it('sorts on size, age (youngest first ascending) and seeders', () => {
    expect(sortRows(searchRows, { column: 'size', direction: 'desc' }).map((r) => r.release.size)).toEqual(
      searchRows.map((r) => r.release.size).sort((a, b) => b - a));
    expect(sortRows(searchRows, { column: 'seeders', direction: 'asc' }).map((r) => r.release.seeders)).toEqual(
      searchRows.map((r) => r.release.seeders).sort((a, b) => a - b));
    const age = sortRows(searchRows, { column: 'age', direction: 'asc' }).map((r) => Date.parse(r.release.publishedAt));
    expect(age).toEqual(age.slice().sort((a, b) => b - a));
    expect(sortRows(searchRows, undefined)).toEqual(searchRows);
    expect(sortRows(searchRows, { column: 'title', direction: 'asc' })).toEqual(searchRows);
  });

  it('sorts from the header', async () => {
    const onsort = vi.fn();
    const { container, getByRole } = render(ReleaseSearchTable, { rows: searchRows, mode: 'table', onsort });
    await fireEvent.click(getByRole('button', { name: 'Size' }));
    expect(onsort).toHaveBeenCalledWith({ column: 'size', direction: 'asc' });
    expect(at(container, 0).querySelector('.title')!.getAttribute('title')).toBe(sortRows(searchRows, { column: 'size', direction: 'asc' })[0].release.title);
  });

  it('grabs from the row actions and the keyboard', async () => {
    const ongrab = vi.fn();
    const { container } = render(ReleaseSearchTable, { rows: searchRows, mode: 'table', ongrab, parseHref: (r: SearchRow) => `#/search/parse?title=${encodeURIComponent(r.release.title)}` });
    const row = at(container, 1);
    await fireEvent.keyDown(row, { key: 'Enter', ctrlKey: true });
    await fireEvent.keyDown(row, { key: 'Enter', metaKey: true });
    await fireEvent.keyDown(row, { key: ' ' });
    expect(ongrab.mock.calls).toEqual([[searchRows[1], 'grab'], [searchRows[1], 'grab'], [searchRows[1], 'reasons']]);
    expect(menu(row).map(label)).toEqual(['Grab…', 'Show parse']);
    await fireEvent.click(menu(row)[0]);
    expect(ongrab).toHaveBeenLastCalledWith(searchRows[1], 'grab');
  });

  it('opens the parse of a row', async () => {
    const go = vi.fn();
    const { container } = render(ReleaseSearchTable, { rows: searchRows, mode: 'table', ongrab: () => {}, parseHref: (r: SearchRow) => `#/search/parse?title=${r.key}`, onnavigate: go });
    await fireEvent.click(menu(at(container, 0))[1]);
    expect(go).toHaveBeenCalledWith(`#/search/parse?title=${searchRows[0].key}`);
  });

  it('says "Would grab" for a kind in shadow mode', async () => {
    const { container } = render(ReleaseSearchTable, { rows: searchRows, mode: 'table', ongrab: () => {}, shadow: true });
    expect(menu(at(container, 0)).map(label)).toEqual(['Would grab…']);
  });

  it('keeps the DOM near one viewport for 2,000 rows', () => {
    const { container } = render(ReleaseSearchTable, { rows: manyRows, mode: 'table' });
    expect(container.querySelectorAll('[data-index]').length).toBeLessThan(40);
  });

  it('shows rows as a list on a phone', () => {
    const { container } = render(ReleaseSearchTable, { rows: searchRows, mode: 'list' });
    expect(container.querySelector('table')).toBeNull();
    expect(container.querySelectorAll('[data-index]').length).toBe(searchRows.length);
  });
});
