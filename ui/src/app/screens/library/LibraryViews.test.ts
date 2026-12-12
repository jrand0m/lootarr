// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import RecycleView from './RecycleView.svelte';
import UnmappedView from './UnmappedView.svelte';
import { nowDate } from '../../../lib/storybook/fixtures';
import { notScannedSummary, recycledRows, recycleSummary, unmappedRows, unmappedSummary } from '../../../lib/storybook/library-fixtures';

describe('RecycleView', () => {
  it('lists recycled files with why they are kept', () => {
    render(RecycleView, { props: { rows: recycledRows, summary: recycleSummary, now: nowDate } });
    expect(screen.getByText('6 files · 16.1 GB')).toBeTruthy();
    expect(screen.getByText('Files are kept')).toBeTruthy();
    expect(screen.getAllByText('Kept (purge is in dry-run)').length).toBeGreaterThan(0);
  });

  it('asks before a restore that recycles the file in its place, then restores with replace', async () => {
    const onrestore = vi.fn(async () => {});
    render(RecycleView, { props: { rows: recycledRows, summary: recycleSummary, now: nowDate, restoring: recycledRows[0], onrestore } });
    await fireEvent.click(await screen.findByRole('button', { name: 'Restore' }));
    await waitFor(() => expect(onrestore).toHaveBeenCalledWith(recycledRows[0], true));
  });

  it('states count and size before a purge', async () => {
    const onpurge = vi.fn();
    render(RecycleView, { props: { rows: recycledRows, summary: recycleSummary, now: nowDate, purging: recycledRows.slice(2, 4), onpurge } });
    expect(await screen.findByText('Purge 2 files (9.4 GB)? This cannot be undone.')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: 'Purge now' }));
    expect(onpurge).toHaveBeenCalledWith(recycledRows.slice(2, 4));
  });
});

describe('UnmappedView', () => {
  it('groups files by folder with suggestions and warns about an unavailable root', () => {
    render(UnmappedView, { props: { rows: unmappedRows, summary: unmappedSummary, now: nowDate } });
    expect(screen.getByText('6 files in 3 root folders · last scan 2 h ago')).toBeTruthy();
    expect(screen.getAllByText('/media/movies/Dockside · 2 files').length).toBeGreaterThan(0);
    expect(screen.getByText('/media/music is unavailable')).toBeTruthy();
    expect(screen.getAllByText('Berth Seven (2023)').length).toBeGreaterThan(0);
  });

  it('offers Scan now before the first scan', async () => {
    const onscan = vi.fn();
    render(UnmappedView, { props: { rows: [], summary: notScannedSummary, now: nowDate, onscan } });
    expect(screen.getByText('Not scanned yet')).toBeTruthy();
    await fireEvent.click(screen.getAllByRole('button', { name: 'Scan now' })[0]);
    expect(onscan).toHaveBeenCalled();
  });

  it('adopts selected files with hand-picked targets and confirms replacing current files', async () => {
    const onadopt = vi.fn();
    const onreplace = vi.fn();
    render(UnmappedView, { props: { rows: unmappedRows, summary: unmappedSummary, now: nowDate, selected: ['1', '4'],
      picks: { 4: { label: 'Dockside Nights (2019)', items: [{ kind: 'movie', id: 14 }] } }, onadopt, onreplace, occupied: 3 } });
    expect(await screen.findByText('3 items already have a file. Their current files move to the recycle area.')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: 'Adopt and replace' }));
    expect(onreplace).toHaveBeenCalled();
    await fireEvent.click(screen.getByRole('button', { name: 'Adopt 2' }));
    expect(onadopt).toHaveBeenCalledWith([{ id: 1 }, { id: 4, items: [{ kind: 'movie', id: 14 }] }], false);
  });
});
