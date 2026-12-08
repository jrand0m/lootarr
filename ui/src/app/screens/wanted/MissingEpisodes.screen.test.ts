// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/svelte';
import MissingEpisodes from './MissingEpisodes.svelte';
import { appContextKey } from '../../context.svelte';
import type { Download, Episode, WantedEpisode } from '../../api/types';

const ep = (id: number, number: number): Episode => ({
  id, seriesId: 7, season: 8, number, title: `Episode ${number}`, airAt: '2012-01-01T00:00:00Z', monitored: true, inMetadata: true, status: 'missing',
});
const wanted = (e: Episode): WantedEpisode => ({ episode: e, series: { id: 7, title: 'Example Show', year: 2005 }, reason: 'missing', available: true });
const pack: Download = {
  id: 1, downloader: 'q', downloadId: 'x', protocol: 'torrent', kind: 'tv', grabId: 1, title: 'Example.Show.S01-S21.720p', state: 'stalled',
  links: [{ item: { kind: 'tv', id: 10 }, status: 'pending' }, { item: { kind: 'tv', id: 11 }, status: 'pending' }],
  progress: 0.854, size: 38e9, downloaded: 0, speed: 0, eta: 0, seeders: 0, peers: 0, category: 'tv', held: false, addedAt: '',
};

function mount() {
  const api = {
    page: vi.fn(async () => ({ items: [wanted(ep(10, 1)), wanted(ep(12, 3))] })),
    all: vi.fn(async (path: string) => (path === 'queue' ? [pack] : [])),
  };
  const live = { on: () => () => {}, onreconnect: () => () => {} };
  render(MissingEpisodes, { context: new Map([[appContextKey, { api, live, toasts: { push: vi.fn() }, navigate: vi.fn() }]]) });
  return api;
}

describe('Wanted › Missing › TV', () => {
  it('shows an episode a pack in the queue covers as queued in a pack, the others as missing', async () => {
    const api = mount();
    const row = (await screen.findByText('S08E01')).closest('tr') as HTMLElement;
    expect(within(row).getByText(/pack · 85%/)).toBeTruthy();
    const other = screen.getByText('S08E03').closest('tr') as HTMLElement;
    expect(within(other).queryByText(/pack/)).toBeNull();
    expect(api.all).toHaveBeenCalledWith('queue', expect.anything());
  });
});
