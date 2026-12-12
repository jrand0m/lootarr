// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import Releases from './Releases.svelte';
import { appContextKey } from '../../context.svelte';
import type { SearchLine } from '../../search.svelte';

const release = (id: string, title: string, categories = [2040]) => ({
  id, title, protocol: 'torrent', size: 4_000_000_000, publishedAt: '2026-12-08T10:00:00Z', indexers: null, categories, seeders: 12, peers: 3,
});
const ok = (source: string, count: number) => ({ source: { source, name: source.toUpperCase(), state: 'ok', count, ms: 40, final: true } }) as SearchLine;
const summary = (s: Record<string, unknown> = {}) => ({ summary: { done: true, indexers: 2, ok: 2, skipped: 0, failed: 0, timedOut: 0, releases: 1, truncated: false, ...s } }) as SearchLine;
const docks = [
  { source: { source: 'one', name: 'ONE', state: 'pending', count: 0, ms: 0, final: false } },
  { record: { key: 'h:a', indexer: { key: 'one', name: 'ONE' }, release: release('one:1', 'Dockside.2026.1080p.WEB-DL-GRP') } },
  ok('one', 1),
  { record: { key: 'h:a', indexer: { key: 'two', name: 'TWO' }, release: release('two:1', 'Dockside.2026.1080p.WEB-DL-GRP') } },
  ok('two', 1),
  summary(),
] as SearchLine[];

const decided = {
  release: release('one:1', 'Dockside.2026.1080p.WEB-DL-GRP'),
  decision: { releaseId: 'one:1', accepted: true, reasons: [], quality: 'WEBDL-1080p', resolution: 1080, formatScore: 10, rankKey: '1' },
};

function mount(lines: SearchLine[], o: { mode?: string; grab?: () => unknown } = {}) {
  const posts: [string, unknown][] = [];
  const streamed: string[] = [];
  const api = {
    async *stream(path: string) { streamed.push(path); for (const l of lines) yield l; },
    list: vi.fn(async (path: string) => (path === 'indexers' ? [{ key: 'one', name: 'ONE' }, { key: 'two', name: 'TWO' }] : [{ kind: 'movie', id: 42, title: 'Dockside', year: 2026, matched: true }])),
    post: vi.fn(async (path: string, body: unknown) => {
      posts.push([path, body]);
      if (path === 'search/decisions') return { decision: decided, grab: { method: 'POST', path: '/api/v1/grabs', body: { movieId: 42, releaseId: 'one:1' } }, mode: o.mode ?? 'active' };
      return o.grab?.() ?? {};
    }),
  };
  const toasts = { push: vi.fn() };
  const navigate = vi.fn();
  const status = { data: { enabledKinds: ['movie', 'tv'] } };
  render(Releases, { context: new Map([[appContextKey, { api, toasts, navigate, status }]]) });
  return { api, posts, streamed, toasts, navigate };
}

beforeEach(() => history.replaceState(null, '', '#/search'));
const openGrab = () => fireEvent.keyDown(document.querySelector<HTMLElement>('[data-index="0"]')!, { key: 'Enter', ctrlKey: true });

describe('Search › Releases screen', () => {
  it('invites a search and searches nothing until there are words', () => {
    const m = mount(docks);
    expect(screen.getByRole('heading', { level: 2, name: 'Search every indexer at once' })).toBeTruthy();
    expect((screen.getByRole('button', { name: 'Search' }) as HTMLButtonElement).disabled).toBe(true);
    expect(m.streamed).toEqual([]);
  });

  it('runs the search of the page link and merges a release found on two indexers into one row', async () => {
    history.replaceState(null, '', '#/search?q=Dockside&kind=movie');
    const m = mount(docks);
    await screen.findByText('Dockside.2026.1080p.WEB-DL-GRP');
    expect(m.streamed).toEqual(['search/releases?q=Dockside&kind=movie']);
    expect(document.querySelectorAll('[data-index]')).toHaveLength(1);
    expect(screen.getByText('1 release')).toBeTruthy();
  });

  it('searches on Enter with the typed words', async () => {
    const m = mount(docks);
    const box = screen.getByRole('searchbox', { name: 'Search for' });
    await fireEvent.input(box, { target: { value: 'Dockside' } });
    await fireEvent.submit(box.closest('form')!);
    await waitFor(() => expect(m.streamed).toEqual(['search/releases?q=Dockside']));
    expect(location.hash).toBe('#/search?q=Dockside');
  });

  it('names the indexers that failed beside the results', async () => {
    history.replaceState(null, '', '#/search?q=Dockside');
    const failed = { source: { source: 'two', name: 'TWO', state: 'failed', message: 'HTTP 503', count: 0, ms: 5, final: true } } as SearchLine;
    mount([docks[1], ok('one', 1), failed, summary({ ok: 1, failed: 1 })]);
    await screen.findByText('Some indexers did not answer');
    expect(screen.getByText(/TWO: HTTP 503/)).toBeTruthy();
  });

  it('lists every failure when no indexer answered', async () => {
    history.replaceState(null, '', '#/search?q=Dockside');
    const failed = { source: { source: 'two', name: 'TWO', state: 'timeout', message: 'no answer within 20s', count: 0, ms: 5, final: true } } as SearchLine;
    mount([failed, summary({ ok: 0, timedOut: 1, releases: 0 })]);
    await screen.findByText('No indexer answered');
    expect(document.querySelector('.failures')!.textContent).toBe('TWO: no answer within 20s');
  });

  it('points to the indexer settings when none is set up', async () => {
    history.replaceState(null, '', '#/search?q=Dockside');
    mount([summary({ indexers: 0, ok: 0, releases: 0 })]);
    const add = await screen.findByRole('link', { name: 'Add an indexer' });
    expect(add.getAttribute('href')).toBe('#/settings/indexers');
  });

  it('says when the results were cut', async () => {
    history.replaceState(null, '', '#/search?q=Dockside');
    mount([docks[1], ok('one', 1), summary({ truncated: true })]);
    await screen.findByText(/Showing the first 1 releases/);
  });

  it('grabs a result for the item the title names and offers the queue', async () => {
    history.replaceState(null, '', '#/search?q=Dockside');
    const m = mount(docks);
    await screen.findByText('Dockside.2026.1080p.WEB-DL-GRP');
    await openGrab();
    const grab = await screen.findByRole('button', { name: 'Grab' });
    await waitFor(() => expect((grab as HTMLButtonElement).disabled).toBe(false));
    expect(m.posts[0]).toEqual(['search/decisions', { releaseId: 'one:1', item: { kind: 'movie', id: 42 } }]);
    await fireEvent.click(grab);
    await waitFor(() => expect(m.posts[1]).toEqual(['grabs', { movieId: 42, releaseId: 'one:1' }]));
    await waitFor(() => expect(m.toasts.push).toHaveBeenCalled());
    const toast = m.toasts.push.mock.lastCall![0];
    expect(toast).toMatchObject({ message: 'Grab sent: Dockside.2026.1080p.WEB-DL-GRP', actionLabel: 'Open queue' });
    toast.onaction();
    expect(m.navigate).toHaveBeenCalledWith('/activity/queue');
  });

  it('records the grab in shadow mode', async () => {
    history.replaceState(null, '', '#/search?q=Dockside');
    const { ApiError } = await import('../../api/client');
    const m = mount(docks, { mode: 'shadow', grab: () => { throw new ApiError(409, { code: 'shadowed', message: 'shadow mode' }); } });
    await screen.findByText('Dockside.2026.1080p.WEB-DL-GRP');
    await openGrab();
    const grab = await screen.findByRole('button', { name: 'Would grab' });
    await waitFor(() => expect((grab as HTMLButtonElement).disabled).toBe(false));
    await fireEvent.click(grab);
    await waitFor(() => expect(m.toasts.push).toHaveBeenCalled());
    expect(m.toasts.push.mock.lastCall![0]).toMatchObject({ message: 'Would grab Dockside.2026.1080p.WEB-DL-GRP (shadow mode)' });
  });

  it('leads from a row to its parse', async () => {
    history.replaceState(null, '', '#/search?q=Dockside');
    mount(docks);
    await screen.findByText('Dockside.2026.1080p.WEB-DL-GRP');
    const parse = [...document.querySelectorAll<HTMLButtonElement>('[data-index="0"] [role="group"] li button')].find((b) => b.textContent?.includes('Show parse'))!;
    await fireEvent.click(parse);
    expect(location.hash).toBe('#/search/parse?title=Dockside.2026.1080p.WEB-DL-GRP');
  });
});
