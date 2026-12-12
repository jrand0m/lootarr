// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import Connections from './Connections.svelte';
import Connection from './Connection.svelte';
import { appContextKey } from '../../context.svelte';
import type { IntegrationRow } from '../../api/types';
import { integrationManifests, integrationRows, rowsOf } from '../../../lib/storybook/integration-fixtures';

function context(row?: IntegrationRow) {
  const api = {
    list: vi.fn(async (path: string, _query?: unknown) => (path === 'integrations' ? integrationRows : integrationManifests)),
    get: vi.fn(async () => row),
    post: vi.fn(async (path: string) => (path.startsWith('notifications/') ? { title: 'Imported Dockside Story', body: '', sent: true } : { ok: true, message: 'connected', elapsedMs: 3 })),
    put: vi.fn(), del: vi.fn(),
  };
  const live = { on: () => () => {}, onreconnect: () => () => {} };
  return { api, ctx: new Map([[appContextKey, { api, live, toasts: { push: vi.fn() }, navigate: vi.fn() }]]) };
}

describe('Connections screen', () => {
  it('groups notifications, media servers and chat bots with what each notification receives', async () => {
    const { api, ctx } = context();
    render(Connections, { context: ctx });
    await screen.findAllByText('Phone and chat');
    expect(api.list.mock.calls.find((c) => c[0] === 'integrations')![1]).toBeUndefined();
    expect(screen.getByRole('tab', { name: /Notifications/ }).textContent).toContain('2');
    expect(screen.getByRole('tab', { name: /Media servers/ }).textContent).toContain('1');
    expect(screen.getAllByText('Grabbed, Imported, Health').length).toBeGreaterThan(0);
    // No groups named: the defaults.
    expect(screen.getAllByText('Grabbed, Imported, Upgraded, Download failed, Import failed, Needs you').length).toBeGreaterThan(0);
  });

  it('offers no add for chat bots', async () => {
    const { ctx } = context();
    render(Connections, { context: ctx });
    await screen.findAllByText('Phone and chat');
    expect(screen.getByRole('button', { name: 'Add notification' })).toBeTruthy();
    await fireEvent.click(screen.getByRole('tab', { name: /Chat/ }));
    await screen.findAllByText('Telegram bot');
    expect(screen.queryByRole('button', { name: /^Add/ })).toBeNull();
  });
});

describe('Connection screen', () => {
  const [phone] = rowsOf('notifications');
  const [plex] = rowsOf('mediaServers');
  const [bot] = rowsOf('chatbots');

  it('sends a test message through a notification and shows the outcome', async () => {
    const { api, ctx } = context(phone);
    render(Connection, { props: { params: { id: 'notifications.phone' } }, context: ctx });
    await fireEvent.click(await screen.findByRole('button', { name: 'Send test' }));
    await screen.findByText('1 of 1 passed');
    expect(api.get).toHaveBeenCalledWith('integrations/notifications/phone', undefined, expect.anything());
    expect(api.post).toHaveBeenCalledWith('notifications/phone/test');
  });

  it('does not send a test through a notification that is off', async () => {
    const { ctx } = context({ ...phone, enabled: false });
    render(Connection, { props: { params: { id: 'notifications.phone' } }, context: ctx });
    expect((await screen.findByRole('button', { name: 'Send test' }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('tests a media server through its integration', async () => {
    const { api, ctx } = context(plex);
    render(Connection, { props: { params: { id: 'mediaServers.plex' } }, context: ctx });
    await fireEvent.click(await screen.findByRole('button', { name: 'Test' }));
    await waitFor(() => expect(api.post).toHaveBeenCalledWith('integrations/mediaServers/plex/test'));
  });

  it('shows a chat bot read-only', async () => {
    const { ctx } = context(bot);
    render(Connection, { props: { params: { id: 'chatbots.tg' } }, context: ctx });
    await screen.findByRole('button', { name: 'Test' });
    expect(screen.queryByRole('button', { name: 'Edit' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete…' })).toBeNull();
  });
});
