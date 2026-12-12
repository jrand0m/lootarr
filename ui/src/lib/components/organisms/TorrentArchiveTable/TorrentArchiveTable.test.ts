// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent, waitFor } from '@testing-library/svelte';
import { tick } from 'svelte';
import TorrentArchiveTable, { type ArchiveRow } from './TorrentArchiveTable.svelte';

const row = (o: Partial<ArchiveRow> = {}): ArchiveRow => ({
  id: 7, name: 'The.Long.Haul.S02.1080p', client: 'qbittorrent', infoHash: 'ab'.repeat(20), category: 'tv', size: 4.1e9, phase: 'stopped', grabbed: true,
  verdict: 'in-library', firstSeen: '2026-11-20T10:00:00Z', lastSeen: '2026-11-22T13:05:00Z', inClient: false, private: false, ...o,
});
const now = new Date('2026-11-22T14:05:00Z');
const base = { rows: [row()], loadmagnet: async () => 'magnet:?xt=urn:btih:abab', mode: 'table', now };

describe('TorrentArchiveTable', () => {
  it('lists name, client, size, phase, grabbed, library verdict and last seen', () => {
    const { getByRole } = render(TorrentArchiveTable, { ...base, rows: [row({ verdict: '', grabbed: false })] });
    const cells = [...getByRole('table').querySelectorAll('tbody tr td')].map((td) => td.textContent?.trim());
    expect(cells).toContain('The.Long.Haul.S02.1080p');
    expect(cells).toContain('qbittorrent');
    expect(cells).toContain('4.1 GB');
    expect(cells.some((c) => c?.startsWith('Stopped'))).toBe(true);
    expect(cells).toContain('No');
    expect(cells.some((c) => c?.startsWith('Not checked yet'))).toBe(true);
    expect(cells.some((c) => c?.startsWith('1h ago'))).toBe(true);
  });

  it('switches the filter with chips, one at a time, and reports the change', async () => {
    const onfilterchange = vi.fn();
    const { getByRole } = render(TorrentArchiveTable, { ...base, onfilterchange });
    const group = getByRole('group', { name: 'Show' });
    expect([...group.querySelectorAll('button')].map((b) => [b.textContent?.trim(), b.getAttribute('aria-pressed')])).toEqual([
      ['All', 'true'], ['In client', 'false'], ['Grabbed', 'false'], ['Not grabbed', 'false'], ['Removed', 'false'],
    ]);
    await fireEvent.click(getByRole('button', { name: 'Removed' }));
    expect(onfilterchange).toHaveBeenCalledWith('removed');
    expect(getByRole('button', { name: 'Removed' }).getAttribute('aria-pressed')).toBe('true');
    expect(getByRole('button', { name: 'All' }).getAttribute('aria-pressed')).toBe('false');
    await fireEvent.click(getByRole('button', { name: 'Removed' }));
    expect(onfilterchange).toHaveBeenCalledOnce();
  });

  it('offers "Show all" when a filter leaves nothing', async () => {
    const onfilterchange = vi.fn();
    const { getByText, getByRole } = render(TorrentArchiveTable, { ...base, rows: [], filter: 'removed', onfilterchange });
    expect(getByText('No torrents here')).toBeTruthy();
    await fireEvent.click(getByRole('button', { name: 'Show all' }));
    expect(onfilterchange).toHaveBeenCalledWith('all');
  });

  it('says what fills an empty archive', () => {
    const { getByText } = render(TorrentArchiveTable, { ...base, rows: [] });
    expect(getByText('No torrents archived yet')).toBeTruthy();
  });

  it('loads the next page by cursor when the end comes into view', () => {
    const onloadmore = vi.fn();
    render(TorrentArchiveTable, { ...base, hasMore: true, onloadmore });
    expect(onloadmore).toHaveBeenCalledTimes(1);
  });

  it('fetches the magnet only when a row opens, once, into a copyable value', async () => {
    const loadmagnet = vi.fn(async () => 'magnet:?xt=urn:btih:abab');
    const { getByRole, findByRole, container } = render(TorrentArchiveTable, { ...base, loadmagnet });
    expect(loadmagnet).not.toHaveBeenCalled();
    await fireEvent.click(getByRole('button', { name: 'Show details for The.Long.Haul.S02.1080p' }));
    expect(loadmagnet).toHaveBeenCalledWith(row());
    expect(await findByRole('button', { name: 'Copy Magnet of The.Long.Haul.S02.1080p' })).toBeTruthy();
    expect(container.textContent).toContain('magnet:?xt=urn:btih:abab');
    const r = container.querySelector<HTMLElement>('[data-index="0"]')!;
    await fireEvent.keyDown(r, { key: 'ArrowLeft' });
    await fireEvent.keyDown(r, { key: 'ArrowRight' });
    expect(loadmagnet).toHaveBeenCalledOnce();
  });

  it('masks a private torrent\'s magnet until shown and says why', async () => {
    const { getByRole, findByRole, container } = render(TorrentArchiveTable, { ...base, rows: [row({ private: true })] });
    await fireEvent.click(getByRole('button', { name: /Show details/ }));
    expect(await findByRole('button', { name: 'Show Magnet of The.Long.Haul.S02.1080p' })).toBeTruthy();
    expect(container.textContent).not.toContain('magnet:?xt');
    expect(getByRole('img', { name: 'Private torrent' })).toBeTruthy();
  });

  it('turns copy off with a tooltip when no magnet is stored', async () => {
    const { getByRole, findByText } = render(TorrentArchiveTable, { ...base, loadmagnet: async () => '' });
    await fireEvent.click(getByRole('button', { name: /Show details/ }));
    const holder = (await findByText('No magnet stored')).closest('span')!;
    expect(holder.getAttribute('tabindex')).toBe('0');
    expect((getByRole('button', { name: 'Copy magnet of The.Long.Haul.S02.1080p' }) as HTMLButtonElement).disabled).toBe(true);
    await fireEvent.focus(holder);
    await tick();
    expect(document.body.textContent).toContain('No magnet stored for this torrent: the client never reported one.');
  });

  it('offers to try again when the magnet does not load', async () => {
    let fail = true;
    const loadmagnet = vi.fn(async () => { if (fail) throw new Error('down'); return 'magnet:?xt=urn:btih:abab'; });
    const { getByRole, findByRole, container } = render(TorrentArchiveTable, { ...base, loadmagnet });
    await fireEvent.click(getByRole('button', { name: /Show details/ }));
    const again = await findByRole('button', { name: 'Try again' });
    fail = false;
    await fireEvent.click(again);
    await waitFor(() => expect(container.textContent).toContain('magnet:?xt=urn:btih:abab'));
    expect(loadmagnet).toHaveBeenCalledTimes(2);
  });

  it('shows how a removed torrent left its client', async () => {
    const removed = row({ removal: { at: '2026-11-22T12:05:00Z', reason: 'imported and stopped', by: 'automation', filesRemoved: 0, filesKept: 3 } });
    const { getByRole, container } = render(TorrentArchiveTable, { ...base, rows: [removed] });
    await fireEvent.click(getByRole('button', { name: /Show details/ }));
    expect(container.textContent).toContain('3 files kept (library)');
  });

  it('re-downloads and forgets through the row actions, both off while the client holds it', async () => {
    const onredownload = vi.fn();
    const onforget = vi.fn();
    const { getByRole, unmount } = render(TorrentArchiveTable, { ...base, onredownload, onforget });
    await fireEvent.click(getByRole('button', { name: 'Re-download', hidden: true }));
    expect(onredownload).toHaveBeenCalledWith(row());
    await fireEvent.click(getByRole('button', { name: 'Forget', hidden: true }));
    expect(onforget).toHaveBeenCalledWith(row());
    unmount();
    const held = render(TorrentArchiveTable, { ...base, rows: [row({ inClient: true })], onredownload, onforget });
    expect((held.getByRole('button', { name: 'Re-download (the client holds it)', hidden: true }) as HTMLButtonElement).disabled).toBe(true);
    expect((held.getByRole('button', { name: 'Forget (once it leaves the client)', hidden: true }) as HTMLButtonElement).disabled).toBe(true);
  });
});
