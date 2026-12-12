// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import Federation from './Federation.svelte';
import { appContextKey } from '../../context.svelte';
import type { FederationChanges, FederationExperiment, FederationOffer, FederationPeer, FederationStatus, FederationTransfer } from '../../api/types';

const node = { id: 'home', name: 'Home', mode: 'active', protocol: '1' };
const peer = (o: Partial<FederationPeer> = {}): FederationPeer => ({
  id: 'cabin', name: 'Cabin', url: 'https://cabin.example', kinds: ['movie'], status: 'idle', health: 'ok', lastSyncAt: '2026-12-02T11:55:00Z', lag: 0,
  mode: 'active', protocol: '1', paused: '', forgotten: false, fallback: { stalled: 'automatic', notFound: 'manual', afterMisses: 3, downloadLimit: 0, window: '' }, ...o,
});
const status = (peers: FederationPeer[], enabled = true): FederationStatus => ({ enabled, node, peers, pending: 2, compactionHeldBy: [] });
const offer: FederationOffer = { itemKey: 'movie:603', unit: '', title: 'The Matrix', peer: 'cabin', reason: 'stalled', createdAt: '2026-12-02T11:00:00Z' };
const transfer: FederationTransfer = { downloadId: 7, itemKey: 'movie:11', title: 'Star Wars', peer: 'cabin', state: 'downloading', size: 1000, done: 500, rate: 2_000_000 };
const changes: FederationChanges = { items: [{ at: '2026-12-02T11:00:00Z', origin: 'cabin', originName: 'Cabin', kind: 'movie', itemKey: 'movie:603', title: 'Heat', op: 'add', applied: true }] };

const experiment: FederationExperiment = { peer: 'cabin', kind: 'music', startedAt: '2026-12-02T10:00:00Z', itemsTotal: 10, itemsDone: 4, itemsRemaining: 6,
  itemsMissing: 1, itemsFailed: 0, bytesTotal: 2e9, bytesDone: 5e8, bytesRemaining: 1.5e9, estimated: false, rate: 1.5e6, hourRate: 2e6 };

function mount(first: FederationStatus, extra: { transfers?: FederationTransfer[]; offers?: FederationOffer[]; experiments?: FederationExperiment[] } = {}) {
  let current = first;
  const handlers = new Map<string, () => void>();
  const posts: { path: string; body: unknown }[] = [];
  const api = {
    get: vi.fn(async (path: string) => (path === 'federation' ? current : changes)),
    list: vi.fn(async (path: string) => {
      if (path === 'federation/experiments') return extra.experiments ?? [];
      return path === 'federation/transfers' ? extra.transfers ?? [] : extra.offers ?? [];
    }),
    post: vi.fn(async (path: string, body?: unknown) => { posts.push({ path, body }); return undefined; }),
  };
  const live = { on: (p: string, fn: () => void) => { handlers.set(p, fn); return () => handlers.delete(p); }, onreconnect: () => () => {} };
  const toasts = { push: vi.fn() };
  render(Federation, { context: new Map([[appContextKey, { api, live, toasts }]]) });
  return { api, posts, toasts, emit: (type: string) => handlers.get(type)?.(), set: (s: FederationStatus) => { current = s; } };
}
const peerReady = (name: string) => screen.findByRole('button', { name: `Sync now with ${name}` });
const statusCalls = (api: { get: ReturnType<typeof vi.fn> }) => api.get.mock.calls.filter((c) => c[0] === 'federation').length;

describe('Federation screen', () => {
  it('lists peers with their shared kinds, status and lag', async () => {
    mount(status([peer({ lag: 3 }), peer({ id: 'barn', name: 'Barn', kinds: ['music'], health: 'failing' })]));
    await peerReady('Cabin');
    expect(screen.getByRole('button', { name: 'Sync now with Barn' })).toBeTruthy();
    expect(screen.getAllByText('3 changes behind').length).toBeGreaterThan(0);
    expect(screen.getByText('Failing')).toBeTruthy();
    expect(screen.getByText(/Home · active mode · 2 changes waiting/)).toBeTruthy();
    expect(screen.getByText('Heat', { exact: false })).toBeTruthy();
  });

  it('explains an off federation and offers no sync', async () => {
    mount(status([], false));
    await screen.findByText('Federation is off');
    expect(screen.queryByRole('button', { name: 'Sync now' })).toBeNull();
  });

  it('says plainly when no peer has said hello yet', async () => {
    mount(status([]));
    await screen.findByText('No peers yet');
  });

  it('names the modes in a banner while a peer waits on a mode match', async () => {
    mount(status([peer({ mode: 'shadow', paused: 'mode_mismatch' })]));
    await screen.findByText(/^Cabin runs in shadow mode and this node in active mode/);
    expect((screen.getByRole('button', { name: 'Sync now with Cabin' }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('posts "Sync now" for every peer from the page header', async () => {
    const { posts, toasts } = mount(status([peer()]));
    await peerReady('Cabin');
    await fireEvent.click(screen.getByRole('button', { name: 'Sync now' }));
    await waitFor(() => expect(posts).toEqual([{ path: 'federation/sync', body: {} }]));
    expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ tone: 'ok' }));
  });

  it('posts "Sync now" for one peer', async () => {
    const { posts } = mount(status([peer(), peer({ id: 'barn', name: 'Barn' })]));
    await peerReady('Cabin');
    await fireEvent.click(screen.getByRole('button', { name: 'Sync now with Barn' }));
    await waitFor(() => expect(posts).toEqual([{ path: 'federation/sync', body: { peer: 'barn' } }]));
  });

  it('asks before forgetting a peer, then posts', async () => {
    const { posts } = mount(status([peer()]));
    await peerReady('Cabin');
    await fireEvent.click(screen.getByRole('button', { name: 'Forget peer Cabin' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(posts).toEqual([]);
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Forget peer' }));
    await waitFor(() => expect(posts).toEqual([{ path: 'federation/peers/cabin/forget', body: undefined }]));
  });

  it('keeps the peer when the owner cancels', async () => {
    const { posts } = mount(status([peer()]));
    await peerReady('Cabin');
    await fireEvent.click(screen.getByRole('button', { name: 'Forget peer Cabin' }));
    await fireEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Cancel' }));
    expect(posts).toEqual([]);
  });

  it('accepts an offer with "Get from <peer>"', async () => {
    const { posts } = mount(status([peer()]), { offers: [offer] });
    await fireEvent.click(await screen.findByRole('button', { name: /^Get from Cabin/ }));
    await waitFor(() => expect(posts).toEqual([{ path: 'federation/offers/accept', body: { itemKey: 'movie:603', unit: '', peer: 'cabin' } }]));
  });

  it('shows running transfers with progress and speed', async () => {
    mount(status([peer()]), { transfers: [transfer] });
    await screen.findByText('Star Wars');
    expect(screen.getByRole('progressbar', { name: 'Star Wars from Cabin' })).toBeTruthy();
    expect(screen.getByText('2.0 MB/s')).toBeTruthy();
  });

  it('reports a failed action and keeps the page', async () => {
    const { api, toasts } = mount(status([peer()]));
    api.post.mockRejectedValueOnce(new Error('boom'));
    await peerReady('Cabin');
    await fireEvent.click(screen.getByRole('button', { name: 'Sync now' }));
    await waitFor(() => expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ tone: 'error' })));
    expect(screen.getByRole('button', { name: 'Sync now with Cabin' })).toBeTruthy();
  });

  it('loads again on health.changed', async () => {
    const m = mount(status([peer()]));
    await peerReady('Cabin');
    const before = statusCalls(m.api);
    m.set(status([peer(), peer({ id: 'barn', name: 'Barn' })]));
    m.emit('health.changed');
    await peerReady('Barn');
    expect(statusCalls(m.api)).toBeGreaterThan(before);
  });

  it('shows each backfill with its progress and restarts one', async () => {
    const { posts, toasts } = mount(status([peer()]), { experiments: [experiment] });
    const restart = await screen.findByRole('button', { name: 'Restart the music backfill from Cabin' });
    expect(screen.getByText('4 of 10 items · 1 not on the peer')).toBeTruthy();
    expect(screen.getByText('1.5 MB/s overall · 2.0 MB/s last hour')).toBeTruthy();
    await fireEvent.click(restart);
    await waitFor(() => expect(posts).toEqual([{ path: 'federation/experiments', body: { peer: 'cabin', kind: 'music' } }]));
    expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ tone: 'ok', message: 'Backfill of music restarted' }));
  });

  it('hides the backfill section while nothing backfills', async () => {
    mount(status([peer()]));
    await peerReady('Cabin');
    expect(screen.queryByRole('heading', { name: 'Backfill' })).toBeNull();
  });
});
