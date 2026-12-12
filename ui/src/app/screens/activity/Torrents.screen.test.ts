// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import Torrents from './Torrents.svelte';
import { appContextKey } from '../../context.svelte';
import { Client } from '../../api/client';
import type { CleanupGroup, CleanupView, DownloaderView, TorrentOffer, TorrentRecord } from '../../api/types';

const qbit: DownloaderView = {
  key: 'qbittorrent', name: 'qbittorrent', type: 'qbittorrent', protocols: ['torrent'], capabilities: [],
  lifecycle: { supported: true, autoRemove: true, keepSeeding: ['lan'], seedQueueLimit: 'client', effectiveSeedQueueLimit: 0, archived: 3, backfilled: true },
};
const sab: DownloaderView = { key: 'sab', name: 'SABnzbd', type: 'sabnzbd', protocols: ['usenet'], capabilities: [], lifecycle: null };
const group = (key: CleanupGroup['key'], removable: number): CleanupGroup => ({
  key, count: removable + 1, size: 5e9, removable, removableSize: 4e9, kept: 1,
  members: [{ torrentId: 7, name: 'The.Long.Haul.S02', size: 4e9, phase: 'stopped', verdict: 'in-library', removable: true, delete: 0, keep: 3, why: '' }],
});
const view = (removable: number): CleanupView => ({
  client: 'qbittorrent', checkedAt: '2026-12-08T10:00:00Z', checking: 0, excluded: { keepSeeding: 4, held: 1 },
  groups: [group('imported-stopped', removable), group('given-up', 0), group('stuck-untracked', 0), group('finished-untracked', 0)],
});
const record: TorrentRecord = {
  id: 9, client: 'qbittorrent', infoHash: 'cd'.repeat(20), name: 'Harbour.Lights.2024', size: 6e9, category: 'movies', private: false, trackers: [],
  phase: 'gone', grabbed: true, firstSeen: '2026-11-01T10:00:00Z', lastSeen: '2026-12-01T10:00:00Z', inClient: false, metadata: 'stored', verdict: 'in-library',
};
const offer: TorrentOffer = { id: 3, torrentId: 9, name: 'Harbour.Lights.2024', item: { kind: 'movie', id: 4 }, path: '/media/movies/Harbour Lights.mkv', offeredAt: '2026-12-08T09:00:00Z', state: 'open' };

type Answer = [number, unknown];
function mount(routes: Record<string, Answer | Answer[]>) {
  const calls: { method: string; path: string; body?: unknown }[] = [];
  const fetch = vi.fn(async (url: string, init: RequestInit) => {
    const path = url.replace('/api/v1/', '');
    const method = init.method ?? 'GET';
    calls.push({ method, path, body: init.body ? JSON.parse(String(init.body)) : undefined });
    const key = Object.keys(routes).find((k) => `${method} ${path}`.startsWith(k));
    const r = key ? routes[key] : [404, { error: { code: 'not_found', message: 'none' } }];
    const [status, body] = (Array.isArray(r[0]) ? (r as Answer[]).length > 1 ? (r as Answer[]).shift()! : (r as Answer[])[0] : r) as Answer;
    return new Response(status === 204 ? null : JSON.stringify(body), { status });
  });
  const api = new Client({ base: '/api/v1/', fetch: fetch as unknown as typeof globalThis.fetch });
  const live = { on: () => () => {}, onreconnect: () => () => {} };
  const toasts = { push: vi.fn() };
  render(Torrents, { context: new Map([[appContextKey, { api, live, toasts }]]) });
  return { calls, toasts };
}
const base = (extra: Record<string, Answer | Answer[]> = {}) => ({
  'GET downloaders': [200, { items: [qbit, sab] }] as Answer,
  'GET torrents/cleanup': [200, view(2)] as Answer,
  'GET torrents/offers': [200, [offer]] as Answer,
  'GET torrents?': [200, { items: [record] }] as Answer,
  ...extra,
});

beforeEach(() => history.replaceState(null, '', '#/activity/torrents'));

describe('Torrents screen', () => {
  it('lists the repeat downloads and what their removal does', async () => {
    history.replaceState(null, '', '#/activity/torrents?tab=repeats');
    const report = {
      clients: [{ client: 'qbittorrent', automatic: true }], totals: { remove: { count: 1, size: 3e9 }, 'needs-assignment': { count: 1, size: 1e9 } },
      torrents: [
        { torrentId: 4, client: 'qbittorrent', name: 'Futurama.S11E03.720p', category: 'tv', size: 3e9, grabbed: true, phase: 'stopped', group: 'remove',
          reason: 'repeat download of Futurama S11E03: the profile keeps it', items: ['Futurama S11E03'], filesDeleted: 2, filesKept: 0 },
        { torrentId: 5, client: 'qbittorrent', name: 'Mystery.Album', category: 'music', size: 1e9, grabbed: false, phase: 'stopped', group: 'needs-assignment',
          reason: 'the name matches no library item', items: [], filesDeleted: 3, filesKept: 0 },
      ],
    };
    const { calls } = mount(base({ 'GET torrents/redundant': [200, report] }));
    expect(await screen.findByText('Futurama.S11E03.720p')).toBeTruthy();
    expect(screen.getByText('Repeat downloads leave the client on their own. 1 torrent leaves at the next sync.')).toBeTruthy();
    expect(screen.getByText('Leaves at the next sync')).toBeTruthy();
    expect(screen.getByText(': the name matches no library item')).toBeTruthy();
    expect(calls.some((c) => c.path === 'torrents/redundant?client=qbittorrent')).toBe(true);
  });

  it('names the client it leaves alone and shows the four cleanup groups', async () => {
    mount(base());
    await screen.findByText(/^SABnzbd cannot report its torrents/);
    await screen.findByRole('heading', { level: 2, name: 'Imported and finished' });
    expect(screen.getByRole('heading', { level: 2, name: 'Given up' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Remove 2' })).toBeTruthy();
    expect(screen.getByText(/left out: 4 kept seeding, 1 on hold/)).toBeTruthy();
  });

  it('reviews a group\'s members in a table', async () => {
    mount(base());
    await fireEvent.click(await screen.findAllByRole('button', { name: 'Review' }).then((b) => b[0]));
    const table = await screen.findByRole('table', { name: 'Torrents in Imported and finished' });
    expect(within(table).getByText('The.Long.Haul.S02')).toBeTruthy();
  });

  it('confirms the count, asks again when the group changed, then shows the results', async () => {
    const result = { results: [{ torrentId: 7, outcome: 'removed-kept-files', why: '', filesRemoved: 0, filesKept: 3 }], removed: 1, kept: 0, failed: 0 };
    const { calls, toasts } = mount(base({
      'GET torrents/cleanup': [[200, view(2)], [200, view(1)], [200, view(0)]],
      'POST torrents/cleanup/imported-stopped': [[409, { error: { code: 'cleanup_changed', message: 'changed' }, removable: 1 }], [200, result]],
    }));
    await fireEvent.click(await screen.findByRole('button', { name: 'Remove 2' }));
    const dialog = await screen.findByRole('alertdialog', { name: 'Remove 2 torrents from qbittorrent?' });
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Remove 2' }));
    await screen.findByText(/The group changed while you looked: 1 torrent is removable now/);
    expect(screen.getByRole('alertdialog', { name: 'Remove 1 torrent from qbittorrent?' })).toBeTruthy();
    await fireEvent.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Remove 1' }));
    const table = await screen.findByRole('table', { name: 'Cleanup results' });
    expect(within(table).getByText('The.Long.Haul.S02')).toBeTruthy();
    expect(calls.filter((c) => c.method === 'POST').map((c) => c.body)).toEqual([{ client: 'qbittorrent', expect: 2 }, { client: 'qbittorrent', expect: 1 }]);
    expect(toasts.push).toHaveBeenCalledWith({ message: 'Removed 1 torrent', detail: undefined, tone: 'ok' });
  });

  it('shows why a removal failed on its group', async () => {
    mount(base({ 'POST torrents/cleanup/imported-stopped': [503, { error: { code: 'unavailable', message: 'qbittorrent is not answering.' } }] }));
    await fireEvent.click(await screen.findByRole('button', { name: 'Remove 2' }));
    await fireEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Remove 2' }));
    expect((await screen.findByRole('alert')).textContent).toBe('qbittorrent is not answering. Nothing was removed.');
  });

  it('re-downloads from the archive with a toast naming the download', async () => {
    history.replaceState(null, '', '#/activity/torrents?tab=archive');
    const { calls, toasts } = mount(base({ 'POST torrents/9/redownload': [200, { grabId: 2, downloadId: 41 }] }));
    await screen.findByText('Harbour.Lights.2024');
    await fireEvent.click(screen.getByRole('button', { name: 'Re-download', hidden: true }));
    await waitFor(() => expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'Re-downloading Harbour.Lights.2024', detail: 'Download 41 is in the queue.' })));
    expect(calls.some((c) => c.method === 'POST' && c.path === 'torrents/9/redownload')).toBe(true);
  });

  it('accepts and dismisses offers', async () => {
    history.replaceState(null, '', '#/activity/torrents?tab=offers');
    const { calls, toasts } = mount(base({ 'POST torrents/offers/3/accept': [200, { grabId: 2, downloadId: 41 }], 'POST torrents/offers/3/dismiss': [204, null] }));
    await fireEvent.click(await screen.findByRole('button', { name: 'Re-download' }));
    await waitFor(() => expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'Re-downloading Harbour.Lights.2024' })));
    await fireEvent.click(await screen.findByRole('button', { name: 'Dismiss' }));
    await waitFor(() => expect(toasts.push).toHaveBeenCalledWith({ message: 'Dismissed the offer for Harbour.Lights.2024', tone: 'ok' }));
    expect(calls.filter((c) => c.method === 'POST').map((c) => c.path)).toEqual(['torrents/offers/3/accept', 'torrents/offers/3/dismiss']);
  });
});
