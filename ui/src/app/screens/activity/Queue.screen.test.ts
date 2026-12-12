// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import Queue from './Queue.svelte';
import { appContextKey } from '../../context.svelte';

const download = (id: number, title: string) => ({
  id, title, kind: 'movie', state: 'downloading', progress: 0.5, speed: 0, eta: 0, size: 1e9, downloader: 'qbit', protocol: 'torrent', position: id,
});

function mount(hash: string) {
  history.replaceState(null, '', hash);
  const api = {
    list: vi.fn(async (path: string) => (path === 'queue' ? [download(87, 'Another.Show.S02E03'), download(88, 'Example.Movie.2019')] : [])),
    get: vi.fn(async () => ({ items: [], clients: [] })),
    page: vi.fn(async () => ({ items: [] })),
  };
  const live = { on: () => () => {}, onreconnect: () => () => {} };
  const movies = { rows: [], loaded: true, res: {}, ensure: () => {}, title: () => undefined };
  render(Queue, { context: new Map([[appContextKey, { api, live, movies, toasts: { push: vi.fn() }, navigate: vi.fn() }]]) });
}

describe('Queue', () => {
  it('narrows to the download a link names', async () => {
    mount('#/activity/queue?download=88');
    await screen.findAllByText(/Example.Movie.2019/);
    expect(screen.queryByText(/Another.Show.S02E03/)).toBeNull();
  });

  it('lists every download without a link', async () => {
    mount('#/activity/queue');
    await screen.findAllByText(/Example.Movie.2019/);
    expect(screen.getAllByText(/Another.Show.S02E03/).length).toBeGreaterThan(0);
  });
});
