// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import DownloadClients from './DownloadClients.svelte';
import { appContextKey } from '../../context.svelte';
import { ApiError } from '../../api/client';
import type { IntegrationRow } from '../../api/types';
import { downloaderViews, integrationManifests, rowsOf } from '../../../lib/storybook/integration-fixtures';

function mount(rows: IntegrationRow[] = rowsOf('downloadClients')) {
  const handlers = new Map<string, () => void>();
  const api = {
    list: vi.fn(async (path: string) => (path === 'integrations' ? rows : path === 'downloaders' ? downloaderViews : integrationManifests)),
    del: vi.fn(async () => { throw new ApiError(409, { code: 'in_use', message: 'the client has live downloads' }, { downloads: 3 }); }),
    post: vi.fn(), put: vi.fn(), get: vi.fn(),
  };
  const live = { on: (p: string, fn: () => void) => { handlers.set(p, fn); return () => handlers.delete(p); }, onreconnect: () => () => {} };
  render(DownloadClients, { context: new Map([[appContextKey, { api, live, toasts: { push: vi.fn() } }]]) });
  return { api, emit: (type: string) => handlers.get(type)?.() };
}

const integrationCalls = (api: { list: ReturnType<typeof vi.fn> }) => api.list.mock.calls.filter((c) => c[0] === 'integrations');

describe('Download clients screen', () => {
  beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }));
  afterEach(() => vi.useRealTimers());

  it('lists the section joined with the live client state', async () => {
    const { api } = mount();
    await screen.findAllByText('Harbour box');
    expect(integrationCalls(api)[0][1]).toEqual({ section: 'downloadClients' });
    expect(screen.getAllByText('5.0.1').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Dockside usenet').length).toBeGreaterThan(0);
  });

  it('opens the add dialog', async () => {
    mount();
    await screen.findAllByText('Harbour box');
    await fireEvent.click(screen.getAllByRole('button', { name: 'Add download client' })[0]);
    expect(await screen.findByRole('dialog', { name: 'Add download client' })).toBeTruthy();
  });

  it('says how many downloads still use a client it will not delete', async () => {
    const { api } = mount();
    await screen.findAllByText('Dockside usenet');
    const menu = document.querySelector<HTMLElement>('[role="group"][aria-label="Actions for Dockside usenet"]')!;
    await fireEvent.click(within(menu).getByRole('button', { name: /^Delete/, hidden: true }));
    const dialog = await screen.findByRole('alertdialog');
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Delete download client', hidden: true }));
    await waitFor(() => expect(api.del).toHaveBeenCalledWith('integrations/downloadClients/dockside'));
    expect(await screen.findByText(/3 downloads still use this client\. Disable it instead/)).toBeTruthy();
  });

  it('shows an empty section with a config snippet and the way to the export', async () => {
    mount([]);
    await screen.findByText('No download clients yet');
    expect(screen.getByRole('link', { name: 'Start from the export in Configuration' }).getAttribute('href')).toBe('#/settings/configuration');
  });

  it('reloads when health, an integration or the config changes', async () => {
    const { api, emit } = mount();
    await screen.findAllByText('Harbour box');
    for (const type of ['health.changed', 'integration.changed', 'config.applied']) {
      const before = integrationCalls(api).length;
      emit(type);
      await vi.advanceTimersByTimeAsync(500);
      await waitFor(() => expect(integrationCalls(api).length).toBe(before + 1));
    }
  });
});
