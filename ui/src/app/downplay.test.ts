// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import type { Client } from './api/client';
import type { DownplayResult, QueueOrder } from './api/types';
import { downplay, downplayBlocked, downplayNotice, loadOrder, withOrder } from './downplay';

const result = (over: Partial<DownplayResult> = {}): DownplayResult => ({
  dryRun: false, thresholdKiB: 500, downplayed: 0, promoted: 0, clients: [], ...over,
});

describe('downplay', () => {
  it('posts the action and reads the order', async () => {
    const post = vi.fn(async () => result());
    const get = vi.fn(async () => ({ items: [], clients: [] }));
    const api = { post, get } as unknown as Client;
    await downplay(api);
    expect(post).toHaveBeenLastCalledWith('queue/downplay');
    const signal = new AbortController().signal;
    await loadOrder(api, signal);
    expect(get).toHaveBeenLastCalledWith('queue/order', undefined, signal);
  });
});

describe('downplayNotice', () => {
  it('counts what moved', () => {
    expect(downplayNotice(result({ downplayed: 7, promoted: 7, clients: [{ downloader: 'qb', downplayed: [], promoted: [] }] }))).toEqual({
      message: 'Downplayed 7 · moved up 7', tone: 'ok',
      detail: 'Downloads under 500 KiB/s went to the bottom of the client queue; the next 7 in line moved to the top.',
    });
    expect(downplayNotice(result({ downplayed: 1, promoted: 1 })).detail)
      .toBe('Downloads under 500 KiB/s went to the bottom of the client queue; the next in line moved to the top.');
    expect(downplayNotice(result({ downplayed: 1, promoted: 0 })).detail)
      .toBe('Downloads under 500 KiB/s went to the bottom of the client queue; nothing was waiting to take their place.');
  });

  it('says when nothing was stalled', () => {
    expect(downplayNotice(result())).toEqual({
      message: 'Nothing to downplay', tone: 'info',
      detail: 'Every running download is at 500 KiB/s or faster, or started less than 10 minutes ago.',
    });
  });

  it('names the clients it skipped', () => {
    const n = downplayNotice(result({ downplayed: 2, promoted: 2, clients: [
      { downloader: 'qb', downplayed: [], promoted: [] },
      { downloader: 'old box', downplayed: [], promoted: [], skipped: 'unreachable' },
      { downloader: 'sab', downplayed: [], promoted: [], skipped: 'no queue' },
    ] }));
    expect(n.tone).toBe('warn');
    expect(n.detail).toContain('the next 2 in line moved to the top. Skipped old box (could not be reached), sab (keeps no queue lootarr can reorder).');
    expect(downplayNotice(result({ clients: [{ downloader: 'x', downplayed: [], promoted: [], skipped: 'odd' }] })).detail)
      .toContain('Skipped x (odd).');
  });
});

describe('downplayBlocked', () => {
  it('allows the action while the order is unknown or a client has a queue', () => {
    expect(downplayBlocked(undefined)).toBeUndefined();
    expect(downplayBlocked({ items: [], clients: [{ downloader: 'qb', queue: true }, { downloader: 'sab', queue: false, reason: 'no queue' }] })).toBeUndefined();
  });

  it('says why it is off', () => {
    expect(downplayBlocked({ items: [], clients: [] })).toBe('Nothing is waiting in a download client right now.');
    expect(downplayBlocked({ items: [], clients: [{ downloader: 'sab', queue: false, reason: 'no queue' }] }))
      .toBe('No download client keeps a queue lootarr can reorder. Turn on queueing in the client to use this.');
  });
});

describe('withOrder', () => {
  const rows = [{ id: '1', c: 'b' }, { id: '2', c: 'a' }, { id: '3', c: 'a' }, { id: '4', c: 'a' }, { id: '5', c: 'b' }];
  const order: QueueOrder = { clients: [], items: [
    { id: 1, position: 2 }, { id: 2, position: 2 }, { id: 3, position: 1, downplayed: true }, { id: 5, position: 1 },
  ] };

  it('adds the position and mark and sorts by client position, then client', () => {
    const got = withOrder(rows, order, (r) => r.c);
    expect(got.map((r) => r.id)).toEqual(['3', '5', '2', '1', '4']);
    expect(got[0]).toMatchObject({ position: 1, downplayed: true });
    expect(got[1]).toMatchObject({ position: 1, downplayed: false });
    expect(got[4].position).toBeUndefined();
  });

  it('reverses the positioned rows on a descending sort and leaves rows alone without an order', () => {
    expect(withOrder(rows, order, (r) => r.c, 'desc').map((r) => r.id)).toEqual(['1', '2', '5', '3', '4']);
    expect(withOrder(rows, undefined, (r) => r.c).map((r) => r.id)).toEqual(['1', '2', '3', '4', '5']);
  });
});
