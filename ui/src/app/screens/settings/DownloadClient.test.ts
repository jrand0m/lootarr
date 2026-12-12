// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import DownloadClient from './DownloadClient.svelte';
import { appContextKey } from '../../context.svelte';
import { ApiError } from '../../api/client';
import type { DownloaderView, IntegrationRow } from '../../api/types';
import { downloaderViews, integrationManifests, integrationPassed, rowsOf } from '../../../lib/storybook/integration-fixtures';

const [harbour, dockside] = rowsOf('downloadClients');
const harbourClient = downloaderViews[0];
const docksideClient: DownloaderView = { ...harbourClient, key: 'dockside', name: dockside.name, type: 'sabnzbd' };

function mount(first: IntegrationRow, client: DownloaderView, refuse?: string) {
  let row = first;
  const handlers = new Map<string, () => void>();
  const api = {
    get: vi.fn(async (path: string) => (path.startsWith('integrations/') ? row : client)),
    list: vi.fn(async () => integrationManifests),
    post: vi.fn(async (path: string) => {
      if (refuse && path.endsWith(refuse)) throw new ApiError(501, { code: 'unsupported', message: 'unsupported' });
      return path.startsWith('integrations/') ? integrationPassed : client;
    }),
    put: vi.fn(), del: vi.fn(async () => undefined),
  };
  const live = { on: (p: string, fn: () => void) => { handlers.set(p, fn); return () => handlers.delete(p); }, onreconnect: () => () => {} };
  const toasts = { push: vi.fn() };
  const navigate = vi.fn();
  const status = { data: { enabledKinds: ['tv', 'movie'] }, load: vi.fn() };
  render(DownloadClient, { props: { params: { key: first.key } }, context: new Map([[appContextKey, { api, live, toasts, status, navigate }]]) });
  return { api, toasts, navigate, emit: (type: string) => handlers.get(type)?.(), set: (r: IntegrationRow) => { row = r; } };
}
const posted = (api: { post: ReturnType<typeof vi.fn> }) => api.post.mock.calls.map((c) => [c[0], c[1]]);

describe('Download client screen', () => {
  beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }));
  afterEach(() => vi.useRealTimers());

  it('runs the client actions and confirms each with a toast', async () => {
    const { api, toasts } = mount(harbour, harbourClient);
    await fireEvent.click(await screen.findByRole('button', { name: 'Pause all' }));
    await fireEvent.click(screen.getByRole('button', { name: 'Set limits' }));
    await fireEvent.click(screen.getByRole('switch', { name: 'Alternative speed' }));
    await waitFor(() => expect(posted(api)).toEqual([
      ['downloaders/harbourbox/pause-all', undefined],
      ['downloaders/harbourbox/speed-limits', { downKiB: 0, upKiB: 2048 }],
      ['downloaders/harbourbox/alt-speed', { on: true }],
    ]));
    expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ tone: 'ok', message: 'Paused every download' }));
    expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ tone: 'ok', message: 'Speed limits set' }));
  });

  it('resumes a paused client and tests it', async () => {
    const { api } = mount(harbour, { ...harbourClient, stats: { ...harbourClient.stats!, paused: true } });
    await fireEvent.click(await screen.findByRole('button', { name: 'Resume all' }));
    await fireEvent.click(screen.getByRole('button', { name: 'Test' }));
    await waitFor(() => expect(posted(api).map((c) => c[0])).toEqual(['downloaders/harbourbox/resume-all', 'integrations/downloadClients/harbourbox/test']));
  });

  it('shows the torrent lifecycle the client reports', async () => {
    mount(harbour, harbourClient);
    const list = await screen.findByLabelText('Torrent lifecycle of Harbour box');
    expect(list.textContent).toContain('Supported');
  });

  it('says so when the client cannot do an action', async () => {
    const { toasts } = mount(harbour, harbourClient, 'pause-all');
    await fireEvent.click(await screen.findByRole('button', { name: 'Pause all' }));
    expect(await screen.findByText('qBittorrent cannot do that.')).toBeTruthy();
    expect(toasts.push).not.toHaveBeenCalled();
  });

  it('offers edit and delete only for a client added here', async () => {
    mount(harbour, harbourClient);
    await screen.findByRole('button', { name: 'Pause all' });
    expect(screen.queryByRole('button', { name: 'Edit' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete…' })).toBeNull();
    expect(screen.getAllByText('Managed by config').length).toBeGreaterThan(0);
  });

  it('goes back to the list once a client added here is deleted', async () => {
    const { api, navigate } = mount(dockside, docksideClient);
    await fireEvent.click(await screen.findByRole('button', { name: 'Delete…' }));
    await fireEvent.click(await screen.findByRole('button', { name: 'Delete download client', hidden: true }));
    await waitFor(() => expect(navigate).toHaveBeenCalledWith('/settings/download-clients'));
    expect(api.del).toHaveBeenCalledWith('integrations/downloadClients/dockside');
  });

  it('locks a client in place when the config file takes it over while the page is open', async () => {
    const { set, emit } = mount(dockside, docksideClient);
    await fireEvent.click(await screen.findByRole('button', { name: 'Edit' }));
    expect(await screen.findByRole('dialog', { name: 'Dockside usenet' })).toBeTruthy();
    set({ ...dockside, source: 'config', editable: false, managedBy: { key: 'downloadClients.dockside', kind: 'file', file: '/config/lootarr.yml' } });
    emit('config.applied');
    await vi.advanceTimersByTimeAsync(500);
    expect(await screen.findByText('The config file now sets this client, so its settings are locked here.')).toBeTruthy();
    expect(screen.queryByRole('dialog', { name: 'Dockside usenet' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Edit' })).toBeNull();
  });
});
