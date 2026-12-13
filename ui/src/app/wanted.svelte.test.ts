// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import type { Client } from './api/client';
import type { WantedSummary } from './api/types';
import type { LiveEvents } from './live.svelte';
import type { ToastQueue } from '../lib/toast/toasts.svelte';
import { WantedList, WantedSearch } from './wanted.svelte';

interface Row { id: number }
type Page = { items: Row[]; nextCursor?: string };

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}

const summary: WantedSummary = { backlog: { perRun: 30, intervalSeconds: 3600 }, kinds: [{ kind: 'movie', mode: 'active', missing: 2, cutoffUnmet: 0 }] };

function fakeApi(o: { page?: (cursor?: string) => Promise<Page>; post?: () => Promise<unknown> } = {}) {
  const pages: (string | undefined)[] = [];
  const api = {
    page: async (_path: string, cursor?: string) => {
      pages.push(cursor);
      return o.page ? o.page(cursor) : { items: [{ id: 1 }], nextCursor: 'c1' };
    },
    get: async () => summary,
    all: async () => [{ id: 1 }, { id: 2 }],
    post: async () => (o.post ? o.post() : { indexers: 1, failed: 0, releases: 0, accepted: 0 }),
  } as unknown as Client;
  return { api, pages };
}

const toasts = () => ({ push: vi.fn() }) as unknown as ToastQueue;

describe('WantedSearch', () => {
  it('is searching only while the searches run', async () => {
    const hold = deferred<unknown>();
    const { api } = fakeApi({ post: () => hold.promise });
    const s = new WantedSearch({ api, toasts: toasts(), navigate: () => {}, kind: 'movie', noun: 'movie', backlog: () => undefined, reload: () => {} });
    expect(s.searching).toBe(false);
    const run = s.run([1]);
    expect(s.searching).toBe(true);
    hold.resolve({ indexers: 1, failed: 0, releases: 0, accepted: 0 });
    await run;
    expect(s.searching).toBe(false);
  });

  it('asks first while the backlog budget is unknown', async () => {
    const { api } = fakeApi();
    const s = new WantedSearch({ api, toasts: toasts(), navigate: () => {}, kind: 'movie', noun: 'movie', backlog: () => undefined, reload: () => {} });
    await s.all<Row>('wanted/missing', (r) => r.id);
    expect(s.pending).toEqual({ ids: [1, 2], hours: undefined, perRun: undefined });
  });
});

describe('WantedList', () => {
  const list = (api: Client) => new WantedList<Row>({ api, toasts: toasts(), live: {} as LiveEvents, navigate: () => {} }, 'movie', 'missing');

  it('asks before searching everything while the summary is not read yet', async () => {
    const l = list(fakeApi().api);
    await l.search.all<Row>('wanted/missing', (r) => r.id);
    expect(l.search.pending).toEqual({ ids: [1, 2], hours: undefined, perRun: undefined });
  });

  it('reloads quietly, keeping the rows on screen', async () => {
    const l = list(fakeApi().api);
    await Promise.all([l.first.load(), l.summary.load()]);
    l.reload();
    expect(l.first.loading).toBe(false);
    expect(l.summary.loading).toBe(false);
  });

  it('loads more only with a cursor, one page at a time', async () => {
    const hold = deferred<Page>();
    const f = fakeApi({ page: (cursor) => (cursor ? hold.promise : Promise.resolve({ items: [{ id: 1 }] })) });
    const l = list(f.api);
    await l.first.load();
    await l.more();
    expect(f.pages).toEqual([undefined]);
    l.cursor = 'c1';
    const more = l.more();
    expect(l.loadingMore).toBe(true);
    hold.resolve({ items: [{ id: 2 }] });
    await more;
    expect(l.loadingMore).toBe(false);
    expect(l.rows).toEqual([{ id: 1 }, { id: 2 }]);
    expect(f.pages).toEqual([undefined, 'c1']);
  });
});
