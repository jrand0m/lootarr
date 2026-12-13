// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { Client } from './api/client';
import type { CleanupGroup, DownloaderLifecycle, DownloaderView, LiveEvent, TorrentRecord } from './api/types';
import {
  answerOffer, archiveQuery, cleanupConsequences, cleanupGroupCopy, cleanupNotice, confirmCleanup, forgetBlocked, forgetTorrent, lifecycleFacts,
  lifecycleClients, loadArchive, loadCleanup, loadQueueTorrent, loadDownloader, loadDownloaders, loadMagnet, loadOffers, loadTorrent, metadataUrl, redownload, redownloadBlocked, redownloadNotice,
  archiveRow, historyDetail, loadRepeats, removalNote, removalNoteOf, repeatGroupLabel, repeatSummary, seedLimitText, unsupportedBanner,
} from './torrents';

/** A Client over a fake fetch that answers each call from `answers` in order and records the requests. */
function fake(...answers: [status: number, body?: unknown][]) {
  const calls: { method: string; url: string; body?: unknown }[] = [];
  const fetch = vi.fn(async (url: string, init: RequestInit) => {
    calls.push({ method: init.method ?? 'GET', url, body: init.body ? JSON.parse(String(init.body)) : undefined });
    const [status, body] = answers.shift() ?? [200, {}];
    return new Response(status === 204 ? null : JSON.stringify(body ?? {}), { status, headers: { 'Content-Type': 'application/json' } });
  });
  return { api: new Client({ base: '/api/v1/', fetch: fetch as unknown as typeof globalThis.fetch }), calls };
}

const record = (o: Partial<TorrentRecord> = {}): TorrentRecord => ({
  id: 7, client: 'qbittorrent', infoHash: 'ab'.repeat(20), name: 'The.Long.Haul.S02.1080p', size: 4.1e9, category: 'tv', private: false, trackers: [],
  phase: 'stopped', grabbed: true, firstSeen: '2026-11-20T10:00:00Z', lastSeen: '2026-12-08T10:00:00Z', inClient: true, metadata: 'stored', verdict: 'in-library', ...o,
});
const lifecycle = (o: Partial<DownloaderLifecycle> = {}): DownloaderLifecycle => ({
  supported: true, autoRemove: true, keepSeeding: ['lan', 'lootarr-share'], seedQueueLimit: 'client', effectiveSeedQueueLimit: 172800,
  archived: 688, backfilled: true, ...o,
});
const client = (key: string, l?: Partial<DownloaderLifecycle> | null, name = key): DownloaderView =>
  ({ key, name, type: 'qbittorrent', protocols: ['torrent'], capabilities: [], lifecycle: l === null ? null : lifecycle(l) });

describe('archive', () => {
  it('asks for the page of the chosen filter with the cursor and the search', async () => {
    const { api, calls } = fake([200, { items: [record()], nextCursor: 'c2' }]);
    const page = await loadArchive(api, { filter: 'not-grabbed', q: 'haul' }, 'c1');
    expect(page).toEqual({ items: [record()], nextCursor: 'c2' });
    expect(calls[0].url).toBe('/api/v1/torrents?grabbed=false&q=haul&cursor=c1&limit=50');
  });

  it.each([
    ['all', {}],
    ['in-client', { inClient: true }],
    ['grabbed', { grabbed: true }],
    ['not-grabbed', { grabbed: false }],
    ['removed', { inClient: false }],
  ] as const)('filter %s asks for %j', (filter, query) => {
    expect(archiveQuery({ filter })).toEqual({ ...query, q: undefined, client: undefined });
  });

  it('reads one record, its magnet and the URL of its .torrent file', async () => {
    const { api, calls } = fake([200, { ...record(), magnet: 'magnet:?xt=urn:btih:ab' }], [200, { ...record(), magnet: 'magnet:?xt=urn:btih:cd' }]);
    expect((await loadTorrent(api, 7)).magnet).toBe('magnet:?xt=urn:btih:ab');
    expect(await loadMagnet(api, 9)).toBe('magnet:?xt=urn:btih:cd');
    expect(calls.map((c) => c.url)).toEqual(['/api/v1/torrents/7', '/api/v1/torrents/9']);
    expect(metadataUrl(api, 7)).toBe('/api/v1/torrents/7/metadata');
  });

  it('reads an empty magnet as none stored', async () => {
    const { api } = fake([200, { ...record(), magnet: '' }]);
    expect(await loadMagnet(api, 7)).toBe('');
    const { api: none } = fake([200, record()]);
    expect(await loadMagnet(none, 7)).toBe('');
  });

  it('forgets a record and re-adds a torrent to its client', async () => {
    const { api, calls } = fake([204], [200, { grabId: 3, downloadId: 41 }]);
    await forgetTorrent(api, 7);
    expect(await redownload(api, 7)).toEqual({ grabId: 3, downloadId: 41 });
    expect(calls.map((c) => `${c.method} ${c.url}`)).toEqual(['DELETE /api/v1/torrents/7', 'POST /api/v1/torrents/7/redownload']);
  });

  it('says why a record cannot be forgotten or re-added yet', () => {
    expect(forgetBlocked(record({ inClient: true }))).toBe('The client still lists it; it can be forgotten once it leaves the client.');
    expect(forgetBlocked(record({ inClient: false }))).toBeUndefined();
    expect(redownloadBlocked(record({ inClient: true }))).toBe('The client already holds it.');
    expect(redownloadBlocked(record({ inClient: false }))).toBeUndefined();
  });

  it('names the download a re-download started', () => {
    expect(redownloadNotice('The.Long.Haul.S02', { grabId: 3, downloadId: 41 })).toEqual({
      message: 'Re-downloading The.Long.Haul.S02', detail: 'Download 41 is in the queue.', tone: 'ok',
      actionLabel: 'Open queue', onaction: expect.any(Function),
    });
  });
});

describe('queue detail', () => {
  it('fetches the magnet of a queue download that has one stored', async () => {
    const torrent = { id: 7, magnetAvailable: true, private: false };
    const { api, calls } = fake([200, { id: 41, torrent }], [200, { ...record(), magnet: 'magnet:?xt=urn:btih:ab' }]);
    expect(await loadQueueTorrent(api, 41)).toEqual({ torrent, magnet: 'magnet:?xt=urn:btih:ab' });
    expect(calls.map((c) => c.url)).toEqual(['/api/v1/queue/41', '/api/v1/torrents/7']);
  });

  it('asks nothing more when no magnet is stored or the download is no torrent', async () => {
    const removal = { at: '2026-12-08T10:00:00Z', reason: 'cleanup', cause: 'cleanup', by: 'user', filesRemoved: 1, filesKept: 0 };
    const { api, calls } = fake([200, { id: 41, torrent: { id: 7, magnetAvailable: false, private: true, removal } }], [200, { id: 42 }]);
    expect(await loadQueueTorrent(api, 41)).toEqual({ torrent: { id: 7, magnetAvailable: false, private: true, removal }, magnet: '' });
    expect(await loadQueueTorrent(api, '42')).toEqual({ torrent: undefined, magnet: '' });
    expect(calls).toHaveLength(2);
  });
});

describe('cleanup', () => {
  it('asks for a client\'s groups, checking pending files on request', async () => {
    const { api, calls } = fake([200, { client: 'qbittorrent', checkedAt: '', checking: 0, groups: [], excluded: { keepSeeding: 0, held: 0 } }], [200, {}]);
    await loadCleanup(api, 'qbittorrent');
    await loadCleanup(api, 'qbittorrent', true);
    expect(calls.map((c) => c.url)).toEqual(['/api/v1/torrents/cleanup?client=qbittorrent&check=0', '/api/v1/torrents/cleanup?client=qbittorrent&check=1']);
  });

  it('posts the expected count and the chosen torrents, and answers the result', async () => {
    const result = { results: [{ torrentId: 7, outcome: 'removed', why: '', filesRemoved: 0, filesKept: 3 }], removed: 1, kept: 0, failed: 0 };
    const { api, calls } = fake([200, result]);
    expect(await confirmCleanup(api, 'qbittorrent', 'imported-stopped', 538, [7, 9])).toEqual({ changed: false, result });
    expect(calls[0]).toEqual({ method: 'POST', url: '/api/v1/torrents/cleanup/imported-stopped', body: { client: 'qbittorrent', expect: 538, only: [7, 9] } });
  });

  it('leaves `only` out when the whole group goes', async () => {
    const { api, calls } = fake([200, { results: [], removed: 0, kept: 0, failed: 0 }]);
    await confirmCleanup(api, 'qbittorrent', 'given-up', 4);
    expect(calls[0].body).toEqual({ client: 'qbittorrent', expect: 4 });
  });

  it('answers the new count when the group changed since it was shown', async () => {
    const { api } = fake([409, { error: { code: 'cleanup_changed', message: 'The group changed' }, removable: 536 }]);
    expect(await confirmCleanup(api, 'qbittorrent', 'imported-stopped', 538)).toEqual({ changed: true, removable: 536 });
  });

  it('reads the new count from inside the error too', async () => {
    const { api } = fake([409, { error: { code: 'cleanup_changed', message: 'changed', removable: 3 } }]);
    expect(await confirmCleanup(api, 'qbittorrent', 'given-up', 4)).toEqual({ changed: true, removable: 3 });
  });

  it('prefers the count next to the error, zero included, and reads zero when neither says', async () => {
    const { api } = fake([409, { error: { code: 'cleanup_changed', message: 'changed', removable: 3 }, removable: 0 }], [409, { error: { code: 'cleanup_changed', message: 'changed' } }]);
    expect(await confirmCleanup(api, 'qbittorrent', 'given-up', 4)).toEqual({ changed: true, removable: 0 });
    expect(await confirmCleanup(api, 'qbittorrent', 'given-up', 4)).toEqual({ changed: true, removable: 0 });
  });

  it('throws other failures, a 409 of another kind included', async () => {
    const { api } = fake([503, { error: { code: 'unavailable', message: 'qbittorrent is not answering' } }], [409, { error: { code: 'conflict', message: 'busy' } }]);
    await expect(confirmCleanup(api, 'qbittorrent', 'given-up', 4)).rejects.toMatchObject({ status: 503, message: 'qbittorrent is not answering' });
    await expect(confirmCleanup(api, 'qbittorrent', 'given-up', 4)).rejects.toMatchObject({ status: 409, code: 'conflict' });
  });

  it('has a title and a plain description for every group', () => {
    for (const key of ['imported-stopped', 'given-up', 'stuck-untracked', 'finished-untracked'] as const) {
      expect(cleanupGroupCopy(key).title).not.toBe('');
      expect(cleanupGroupCopy(key).description).not.toBe('');
    }
    expect(cleanupGroupCopy('imported-stopped').title).toBe('Imported and finished');
    expect(cleanupGroupCopy('surprise' as CleanupGroup['key'])).toEqual({ title: 'surprise', description: '' });
  });

  it('lists what a confirmation does, with the count and the client', () => {
    expect(cleanupConsequences(538, 'qbittorrent')).toEqual([
      'Stores the magnet of every torrent first, so any of them can come back',
      'Removes 538 torrents from qbittorrent',
      'Deletes a torrent\'s files only where the library holds its own copy; library files always stay',
    ]);
    expect(cleanupConsequences(1, 'qbittorrent')[1]).toBe('Removes 1 torrent from qbittorrent');
  });

  it('sums up the result in one toast', () => {
    expect(cleanupNotice({ results: [], removed: 536, kept: 2, failed: 0 })).toEqual({ message: 'Removed 536 torrents', detail: '2 kept.', tone: 'ok' });
    expect(cleanupNotice({ results: [], removed: 1, kept: 0, failed: 0 })).toEqual({ message: 'Removed 1 torrent', detail: undefined, tone: 'ok' });
    expect(cleanupNotice({ results: [], removed: 3, kept: 1, failed: 2 })).toEqual({ message: 'Removed 3 torrents', detail: '1 kept · 2 failed: see the results.', tone: 'warn' });
    expect(cleanupNotice({ results: [], removed: 0, kept: 0, failed: 1 })).toEqual({ message: 'Removed 0 torrents', detail: '1 failed: see the results.', tone: 'warn' });
  });
});

describe('repeat downloads', () => {
  it('reads the report of one client', async () => {
    const { api, calls } = fake([200, { clients: [], torrents: [], totals: {} }]);
    await loadRepeats(api, 'qbittorrent');
    expect(calls[0].url).toBe('/api/v1/torrents/redundant?client=qbittorrent');
  });

  it('names each group', () => {
    expect(['remove', 'waiting', 'needs-assignment', 'kept'].map((g) => repeatGroupLabel(g as never)))
      .toEqual(['Leaves at the next sync', 'Waits for its seeding', 'Needs a library item', 'Kept']);
  });

  it('says whether the removal runs on its own', () => {
    const on = { clients: [{ client: 'qb', automatic: true }], torrents: [], totals: { remove: { count: 1, size: 9 } } };
    expect(repeatSummary(on, 'qb')).toBe('Repeat downloads leave the client on their own. 1 torrent leaves at the next sync.');
    const two = { ...on, totals: { remove: { count: 2, size: 9 } } };
    expect(repeatSummary(two, 'qb')).toBe('Repeat downloads leave the client on their own. 2 torrents leave at the next sync.');
    const off = { clients: [{ client: 'qb', automatic: false }], torrents: [], totals: {} };
    expect(repeatSummary(off, 'qb')).toBe('Repeat removal is off for this client: this is what it would do. 0 torrents would leave at the next sync.');
    expect(repeatSummary(on, 'sab')).toBe('Repeat removal is off for this client: this is what it would do. 1 torrent would leave at the next sync.');
  });

  it('words a repeat removal in history', () => {
    const ev = { type: 'torrent.removed', occurredAt: '2026-12-12T10:00:00Z', actor: 'automation',
      data: { client: 'qb', cause: 'redundant', by: 'automation', filesRemoved: 2, filesKept: 0 } } as unknown as LiveEvent;
    expect(removalNoteOf(ev)?.reason).toBe('repeat download: the library already has it');
  });
});

describe('offers', () => {
  it('lists the open offers from a list or an items envelope', async () => {
    const offer = { id: 1, torrentId: 7, name: 'Album', item: { kind: 'music', id: 4 }, path: '/music/a.flac', offeredAt: '2026-12-08T10:00:00Z', state: 'open' };
    const { api, calls } = fake([200, [offer]], [200, { items: [offer] }], [200, { items: null }]);
    expect(await loadOffers(api)).toEqual([offer]);
    expect(await loadOffers(api, 'all')).toEqual([offer]);
    expect(await loadOffers(api)).toEqual([]);
    expect(calls.map((c) => c.url)).toEqual(['/api/v1/torrents/offers?state=open', '/api/v1/torrents/offers?state=all', '/api/v1/torrents/offers?state=open']);
  });

  it('lists no offers when the answer has no body', async () => {
    const { api } = fake([204]);
    expect(await loadOffers(api)).toEqual([]);
  });

  it('accepts with a re-download and dismisses without one', async () => {
    const { api, calls } = fake([200, { grabId: 3, downloadId: 41 }], [204]);
    expect(await answerOffer(api, 1, true)).toEqual({ grabId: 3, downloadId: 41 });
    expect(await answerOffer(api, 2, false)).toBeUndefined();
    expect(calls.map((c) => `${c.method} ${c.url}`)).toEqual(['POST /api/v1/torrents/offers/1/accept', 'POST /api/v1/torrents/offers/2/dismiss']);
  });
});

describe('download clients', () => {
  it('lists the configured clients', async () => {
    const { api, calls } = fake([200, { items: [client('qbittorrent')] }]);
    expect(await loadDownloaders(api)).toEqual([client('qbittorrent')]);
    expect(calls[0].url).toBe('/api/v1/downloaders');
  });

  it('reads one client by key', async () => {
    const { api, calls } = fake([200, client('qbit main')]);
    expect((await loadDownloader(api, 'qbit main')).lifecycle?.archived).toBe(688);
    expect(calls[0].url).toBe('/api/v1/downloaders/qbit%20main');
  });

  it('names the clients that cannot report their torrents', () => {
    expect(unsupportedBanner([client('qbittorrent')])).toBeUndefined();
    expect(unsupportedBanner([client('qbittorrent'), client('sab', null, 'SABnzbd')])).toBe(
      'SABnzbd cannot report its torrents, so lootarr leaves it as it is. Archive, cleanup and re-download cover the other clients.');
    expect(unsupportedBanner([client('a', { supported: false }, 'Box A'), client('b', { supported: false }, 'Box B'), client('c', { supported: false }, 'Box C')])).toBe(
      'Box A, Box B and Box C cannot report their torrents, so lootarr leaves them as they are.');
    expect(unsupportedBanner([client('a', { supported: false }, 'Box A'), client('b', { supported: false }, 'Box B')])).toBe(
      'Box A and Box B cannot report their torrents, so lootarr leaves them as they are.');
  });

  it('keeps the clients the cleanup can work on', () => {
    expect(lifecycleClients([client('a'), client('b', null), client('c', { supported: false })]).map((c) => c.key)).toEqual(['a']);
  });

  it('words the seeding-queue limit', () => {
    expect(seedLimitText(lifecycle())).toBe('2d (from the client)');
    expect(seedLimitText(lifecycle({ effectiveSeedQueueLimit: 0 }))).toBe('Off: the client sets no limit');
    expect(seedLimitText(lifecycle({ seedQueueLimit: 'off', effectiveSeedQueueLimit: 0 }))).toBe('Off');
    expect(seedLimitText(lifecycle({ seedQueueLimit: '48h', effectiveSeedQueueLimit: 172800 }))).toBe('2d');
  });

  it('lists the effective settings of a supported client', () => {
    expect(lifecycleFacts(lifecycle({ lastSync: '2026-12-08T10:00:00Z' }))).toEqual([
      { key: 'support', label: 'Torrent lifecycle', value: 'Supported' },
      { key: 'auto', label: 'Remove finished torrents', value: 'On: imported torrents leave the client once it stops them' },
      { key: 'keep', label: 'Kept seeding', value: 'lan, lootarr-share' },
      { key: 'limit', label: 'Seeding-queue limit', value: '2d (from the client)' },
      { key: 'archived', label: 'Archived torrents', value: '688' },
      { key: 'sync', label: 'Last sync', value: '2026-12-08T10:00:00Z', custom: true },
    ]);
  });

  it('says when a client is not supported, removal is off, nothing is kept or a sync failed', () => {
    expect(lifecycleFacts(undefined)).toEqual([{ key: 'support', label: 'Torrent lifecycle', value: 'Not supported: the client cannot report its torrents' }]);
    expect(lifecycleFacts(lifecycle({ supported: false }))).toEqual([{ key: 'support', label: 'Torrent lifecycle', value: 'Not supported: the client cannot report its torrents' }]);
    const facts = lifecycleFacts(lifecycle({ autoRemove: false, keepSeeding: null, lastError: 'timeout', backfilled: false, archived: 0 }));
    expect(facts.find((f) => f.key === 'auto')?.value).toBe('Off: torrents stay until a cleanup');
    expect(facts.find((f) => f.key === 'keep')?.value).toBe('');
    expect(facts.find((f) => f.key === 'archived')?.value).toBe('0 · the first sync is still reading the client');
    expect(facts.find((f) => f.key === 'error')?.value).toBe('timeout');
    expect(facts.find((f) => f.key === 'sync')).toBeUndefined();
  });
});

describe('removalNoteOf (history rows)', () => {
  const ev = (type: string, data: Record<string, unknown>, actor = 'automation'): LiveEvent => ({ eventId: 'e1', type, occurredAt: '2026-12-08T10:00:00Z', actor, data });

  it('maps a torrent lootarr did not grab that left its client', () => {
    expect(removalNoteOf(ev('torrent.removed', { client: 'qbittorrent', name: 'x', reason: 'cleanup', cause: 'cleanup', by: 'user', filesRemoved: 2, filesKept: 0 }))).toEqual({
      at: '2026-12-08T10:00:00Z', client: 'qbittorrent', reason: 'cleanup', by: 'you', filesRemoved: 2, filesKept: 0,
    });
  });

  it('maps a removed download that reports its files', () => {
    expect(removalNoteOf(ev('download.removed', { downloader: 'qbittorrent', reason: 'imported and stopped', cause: 'imported_stopped', filesKept: 3 }))).toEqual({
      at: '2026-12-08T10:00:00Z', client: 'qbittorrent', reason: 'imported and stopped', by: 'automation', filesRemoved: 0, filesKept: 3,
    });
  });

  it('words the cause when the row carries no reason', () => {
    const note = (cause: string) => removalNoteOf(ev('download.removed', { downloader: 'q', cause, filesRemoved: 1 }))?.reason;
    expect(note('imported_stopped')).toBe('imported and stopped');
    expect(note('seed_queue_expired')).toBe('imported, waited for a seeding slot past the limit');
    expect(note('given_up')).toBe('lootarr gave up on this download');
    expect(note('cleanup')).toBe('cleanup');
    expect(note('user')).toBe('');
  });

  it('names who removed it from the row, else from the event', () => {
    expect(removalNoteOf(ev('download.removed', { downloader: 'q', requestedBy: 'user', filesRemoved: 1 }))?.by).toBe('you');
    expect(removalNoteOf(ev('download.removed', { downloader: 'q', filesRemoved: 1 }, 'system'))?.by).toBe('lootarr');
    expect(removalNoteOf(ev('torrent.removed', { client: 'q', by: 'rule:stalled' }))?.by).toBe('rule:stalled');
  });

  it('leaves other rows and removals that report no files alone', () => {
    expect(removalNoteOf(ev('download.removed', { downloader: 'qbittorrent', reason: 'Removed by you' }))).toBeUndefined();
    expect(removalNoteOf(ev('download.failed', { downloader: 'qbittorrent', filesRemoved: 1 }))).toBeUndefined();
    expect(removalNoteOf({ eventId: 'e', type: 'torrent.removed', occurredAt: '2026-12-08T10:00:00Z', actor: 'automation' })).toEqual({
      at: '2026-12-08T10:00:00Z', client: '', reason: '', by: 'automation', filesRemoved: 0, filesKept: 0,
    });
  });
});

describe('removalNote (records)', () => {
  const rm = { at: '2026-12-08T10:00:00Z', reason: '', cause: 'given_up', by: 'automation', filesRemoved: 4, filesKept: 1 };
  it('words a record\'s removal like a History row', () => {
    expect(removalNote(rm, 'qbittorrent')).toEqual({ at: rm.at, client: 'qbittorrent', reason: 'lootarr gave up on this download', by: 'automation', filesRemoved: 4, filesKept: 1 });
    expect(removalNote({ ...rm, reason: 'kept seeding too long', by: 'user' }, 'q')).toMatchObject({ reason: 'kept seeding too long', by: 'you' });
    expect(removalNote({ ...rm, cause: 'mystery', by: 'rule' }, 'q')).toMatchObject({ reason: '', by: 'rule' });
  });
  it('words the removal of an archive row and leaves other rows as they are', () => {
    expect(archiveRow(record({ removal: { ...rm, by: 'user' } })).removal).toMatchObject({ by: 'you', reason: 'lootarr gave up on this download' });
    const kept = record();
    expect(archiveRow(kept)).toBe(kept);
  });
});

describe('historyDetail (item timelines)', () => {
  it('words a removal with its files, and other rows as before', () => {
    const at = '2026-12-08T10:00:00Z';
    expect(historyDetail({ eventId: 'e', type: 'download.removed', occurredAt: at, actor: 'automation', data: { downloader: 'qbittorrent', cause: 'imported_stopped', filesKept: 3 } }))
      .toBe('Removed from qbittorrent · imported and stopped · 3 files kept (library)');
    expect(historyDetail({ eventId: 'e', type: 'download.failed', occurredAt: at, actor: 'automation', data: { reason: 'stalled' } })).toBe('stalled');
  });
});
