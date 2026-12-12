// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import Missing from './Missing.svelte';
import MissingEpisodes from './MissingEpisodes.svelte';
import MissingAlbums from './MissingAlbums.svelte';
import { appContextKey } from '../../context.svelte';
import type { Movie, QualityChoices, SearchSummary, WantedEntry, WantedSummary } from '../../api/types';

const movie = (id: number): Movie => ({
  id, tmdbId: id, title: `Movie ${id}`, year: 2020, monitored: true, minAvailability: 'released', profileKey: 'hd', rootFolder: '/m', path: '', addedAt: '',
});
const entry = (id: number): WantedEntry => ({
  movie: movie(id), reason: 'cutoff_unmet', available: true,
  upgrade: { currentQuality: 'hdtv-720p', currentScore: 0, cutoffQuality: 'webdl-1080p', cutoffScore: 0 },
  search: id === 1 ? { misses: 1, lastSearched: '2026-12-08T10:00:00Z', lastResult: { indexers: 2, failed: 0, releases: 12, accepted: 0 } } : undefined,
});
const choices: QualityChoices = { conditionKinds: [], qualities: { movie: [{ id: 'hdtv-720p', name: 'HDTV-720p' }, { id: 'webdl-1080p', name: 'WEBDL-1080p' }] } };
const summaryOf = (o: Partial<WantedSummary> = {}): WantedSummary => ({
  backlog: { perRun: 30, intervalSeconds: 3600 },
  kinds: [{ kind: 'movie', mode: 'active', missing: 1, cutoffUnmet: 2 }, { kind: 'tv', mode: 'active', missing: 0, cutoffUnmet: 0 }], ...o,
});

interface Opts { page?: (path: string, cursor?: string) => Promise<{ items: WantedEntry[]; nextCursor?: string }>; rows?: WantedEntry[]; summary?: WantedSummary; connection?: string; grabbed?: boolean; screenId?: string; component?: typeof Missing }

function mount(o: Opts = {}) {
  let rows = o.rows ?? [entry(1), entry(2)];
  const handlers = new Map<string, () => void>();
  const api = {
    page: vi.fn(o.page ?? (async () => ({ items: rows }))),
    all: vi.fn(async () => rows),
    get: vi.fn(async (path: string) => (path === 'wanted/summary' ? (o.summary ?? summaryOf()) : choices)),
    post: vi.fn(async (): Promise<SearchSummary> => ({ indexers: 1, failed: 0, releases: 1, accepted: 1, grabbed: o.grabbed ? 'Rel' : undefined })),
    put: vi.fn(),
  };
  const live = { connection: o.connection ?? 'live', on: (p: string, fn: () => void) => { handlers.set(p, fn); return () => {}; }, onreconnect: () => () => {} };
  const toasts = { push: vi.fn() };
  const ctx = { api, live, toasts, navigate: vi.fn(), movies: { upsert: vi.fn() }, profiles: { data: [], load: vi.fn() } };
  render(o.component ?? Missing, { props: { screen: o.screenId ?? 'cutoff' }, context: new Map([[appContextKey, ctx]]) });
  return { api, toasts, handlers, setRows: (r: WantedEntry[]) => (rows = r) };
}

describe('Wanted › Cutoff unmet', () => {
  it('loads the next page as the end of the list comes into view', async () => {
    const { api } = mount({ page: async (_p, cursor) => (cursor ? { items: [entry(2)] } : { items: [entry(1)], nextCursor: '1' }) });
    expect(await screen.findByText('Movie 2')).toBeTruthy();
    expect(screen.getByText('Movie 1')).toBeTruthy();
    expect(api.page).toHaveBeenCalledWith('wanted/cutoff', '1', 200);
    expect(api.page).toHaveBeenCalledTimes(2);
  });

  it('says so when the next page cannot be read and keeps the rows', async () => {
    const { toasts } = mount({
      page: async (_p, cursor) => {
        if (cursor) throw new Error('offline');
        return { items: [entry(1)], nextCursor: '1' };
      },
    });
    await waitFor(() => expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: "Couldn't load more", detail: expect.stringContaining('not answering'), tone: 'error' })));
    expect(screen.getByText('Movie 1')).toBeTruthy();
  });

  it('reads its list and the summary and shows the quality step, last searched and last result', async () => {
    const { api } = mount();
    expect(await screen.findByRole('heading', { name: 'Cutoff unmet' })).toBeTruthy();
    expect(api.page).toHaveBeenCalledWith('wanted/cutoff', undefined, 200, undefined, expect.anything());
    expect(api.get).toHaveBeenCalledWith('wanted/summary', undefined, expect.anything());
    const row = (await screen.findByText('Movie 1')).closest('tr') as HTMLElement;
    expect(await within(row).findByRole('img', { name: 'HDTV-720p, working towards WEBDL-1080p' })).toBeTruthy();
    expect(within(row).getByText('12 found, 0 accepted')).toBeTruthy();
    const other = screen.getByText('Movie 2').closest('tr') as HTMLElement;
    expect(within(other).getByText('Never')).toBeTruthy();
    expect(within(other).getByText('Never searched')).toBeTruthy();
    expect(screen.getByText('2 movies below their quality cutoff')).toBeTruthy();
  });

  it('says everything meets its cutoff when empty and links to Missing', async () => {
    mount({ rows: [] });
    expect(await screen.findByText('Everything you have meets its cutoff.')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open Missing' }).getAttribute('href')).toBe('#/wanted/missing');
  });

  it('searches the whole list at once when it fits one backlog run, and offers the queue after a grab', async () => {
    const rows = Array.from({ length: 30 }, (_, i) => entry(i + 1));
    const { api, toasts } = mount({ rows, grabbed: true });
    await fireEvent.click(await screen.findByRole('button', { name: 'Search all' }));
    await waitFor(() => expect(api.post).toHaveBeenCalledTimes(30));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    await waitFor(() => expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'Searched 30 movies: 30 grabbed', actionLabel: 'Open queue' })));
  });

  it('asks first above one backlog run, stating the count and the estimate, and starts nothing until confirmed', async () => {
    const rows = Array.from({ length: 31 }, (_, i) => entry(i + 1));
    const { api } = mount({ rows });
    await fireEvent.click(await screen.findByRole('button', { name: 'Search all' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(dialog.textContent).toContain('Search all 31 movies?');
    expect(dialog.textContent).toContain('about 2 hours');
    expect(api.post).not.toHaveBeenCalled();
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Search 31 movies' }));
    await waitFor(() => expect(api.post).toHaveBeenCalledTimes(31));
    expect(api.post).toHaveBeenCalledWith('movies/31/search');
  });

  it('shows shadow mode and says what it would search', async () => {
    mount({ summary: summaryOf({ kinds: [{ kind: 'movie', mode: 'shadow', missing: 0, cutoffUnmet: 2 }] }) });
    expect(await screen.findByText('Shadow mode')).toBeTruthy();
    expect(await screen.findByRole('button', { name: 'Would search all' })).toBeTruthy();
  });

  it('keeps the rows and says they may be out of date while live updates are paused', async () => {
    mount({ connection: 'offline' });
    expect(await screen.findByText('This may be out of date')).toBeTruthy();
    expect(await screen.findByText('Movie 1')).toBeTruthy();
  });

  it('refetches after an import and the lifted row leaves', async () => {
    const m = mount();
    await screen.findByText('Movie 1');
    m.setRows([entry(2)]);
    m.handlers.get('import.completed')?.();
    await waitFor(() => expect(screen.queryByText('Movie 1')).toBeNull(), { timeout: 2000 });
    expect(screen.getByText('Movie 2')).toBeTruthy();
  });

  it('links the kinds the summary reports, within Cutoff unmet', async () => {
    mount();
    const nav = await screen.findByRole('navigation', { name: 'Media kind' });
    await waitFor(() => expect(within(nav).queryByRole('link', { name: 'Music' })).toBeNull());
    expect(within(nav).getByRole('link', { name: 'Movies' }).getAttribute('href')).toBe('#/wanted/cutoff');
    expect(within(nav).getByRole('link', { name: 'TV' }).getAttribute('href')).toBe('#/wanted/cutoff/tv');
  });

  it('reads the TV and music lists from their endpoints', async () => {
    const tv = mount({ rows: [], component: MissingEpisodes as typeof Missing, screenId: 'cutoffTv' });
    await waitFor(() => expect(tv.api.page).toHaveBeenCalledWith('wanted/cutoff/episodes', undefined, 200, undefined, expect.anything()));
    expect(tv.api.all).not.toHaveBeenCalledWith('queue', expect.anything());
    const music = mount({ rows: [], component: MissingAlbums as typeof Missing, screenId: 'cutoffMusic' });
    await waitFor(() => expect(music.api.page).toHaveBeenCalledWith('wanted/cutoff/albums', undefined, 200, undefined, expect.anything()));
  });

  it('keeps Missing on its own endpoint, asking first above one run there too', async () => {
    const rows = Array.from({ length: 31 }, (_, i) => ({ ...entry(i + 1), reason: 'missing', upgrade: undefined }));
    const { api } = mount({ rows, screenId: 'missing' });
    expect(await screen.findByRole('heading', { name: 'Missing' })).toBeTruthy();
    expect(api.page).toHaveBeenCalledWith('wanted/missing', undefined, 200, undefined, expect.anything());
    await fireEvent.click(await screen.findByRole('button', { name: 'Search all' }));
    expect((await screen.findByRole('alertdialog')).textContent).toContain('31');
  });
});
