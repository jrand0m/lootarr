// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import Automation from './Automation.svelte';
import { appContextKey } from '../../context.svelte';
import type { Rule } from '../../automation';

const rule = (o: Partial<Rule> = {}): Rule => ({
  id: 'deadrelease', description: 'Gives up a torrent proven to have no seeders', defaultMode: 'dry-run', mode: 'dry-run', cap: 5, reversible: false,
  subject: 'download', source: 'default', runNow: { available: true }, acted24h: 2, ...o,
});
const managed = rule({ id: 'recyclepurge', description: 'Deletes recycled files older than 7 days', mode: 'live', source: 'config',
  managed: { key: 'automation.rules.recyclepurge.mode', kind: 'file', file: '/config/lootarr.yml' } });
const leaves = [
  { key: 'automation.rotation.mode', value: 'live', doc: 'How the queue rotates.', managed: { key: 'automation.rotation.mode', kind: 'file', file: '/config/lootarr.yml' } },
  { key: 'automation.rotation.band', value: '10', doc: 'How many torrents download at once.' },
];

type Handler = () => void;
function mount(o: { leavesFail?: boolean } = {}) {
  const handlers = new Map<string, Handler>();
  const api = {
    get: vi.fn(async (path: string) => {
      if (path === 'rules') return { items: [rule(), managed], acted24h: 2 };
      if (path === 'config/effective') {
        if (o.leavesFail) throw new Error('down');
        return { items: leaves };
      }
      throw new Error(path);
    }),
    put: vi.fn(async (_: string, body: { mode: string }) => rule({ mode: body.mode, source: 'stored' })),
    del: vi.fn(async () => rule()),
  };
  const live = { on: (p: string, fn: Handler) => { handlers.set(p, fn); return () => handlers.delete(p); }, onreconnect: () => () => {}, connection: 'live' };
  const toasts = { push: vi.fn() };
  const status = { data: { configSource: { kind: 'file', path: '/config/lootarr.yml' } }, load: vi.fn() };
  render(Automation, { context: new Map([[appContextKey, { api, live, toasts, status }]]) });
  return { api, toasts, emit: (p: string) => handlers.get(p)?.() };
}

describe('Settings › Automation', () => {
  it('lists each rule with its mode and links it to what it did', async () => {
    const { api } = mount();
    const link = await screen.findByRole('link', { name: 'Gives up a torrent proven to have no seeders' });
    expect(link.getAttribute('href')).toBe('#/activity/automation?rule=deadrelease');
    expect(screen.getAllByRole('link', { name: 'Automation' }).some((l) => l.getAttribute('aria-current') === 'page')).toBe(true);
    expect(api.get).toHaveBeenCalledWith('config/effective', { section: 'automation' }, expect.anything());
    const locked = screen.getByRole('radiogroup', { name: 'Mode of Deletes recycled files older than 7 days' });
    expect(within(locked).getAllByRole('radio').every((r) => r.getAttribute('aria-disabled') === 'true' || (r as HTMLButtonElement).disabled)).toBe(true);
  });

  it('asks before a rule goes live and saves on yes', async () => {
    const { api } = mount();
    const group = await screen.findByRole('radiogroup', { name: 'Mode of Gives up a torrent proven to have no seeders' });
    await fireEvent.click(within(group).getByRole('radio', { name: 'Live' }));
    const dialog = await screen.findByRole('alertdialog');
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Switch to live' }));
    await waitFor(() => expect(api.put).toHaveBeenCalledWith('rules/deadrelease/mode', { mode: 'live' }));
  });

  it('shows the automation settings with where the config sets them', async () => {
    mount();
    await screen.findByText('automation.rotation.band');
    expect(screen.getByText('10')).toBeTruthy();
    expect(screen.getByText('How many torrents download at once.')).toBeTruthy();
    expect(document.querySelector('[title="Managed by automation.rotation.mode via config file /config/lootarr.yml"]')).not.toBeNull();
    expect(screen.getByText(/Thresholds and limits are set in the config/)).toBeTruthy();
  });

  it('says when the settings could not be read', async () => {
    mount({ leavesFail: true });
    await screen.findByText('Couldn’t read the automation settings');
    expect(screen.getByRole('link', { name: 'Gives up a torrent proven to have no seeders' })).toBeTruthy();
  });

  it('follows rule events', async () => {
    const { api, emit } = mount();
    await screen.findByRole('link', { name: 'Gives up a torrent proven to have no seeders' });
    emit('rule.*');
    await waitFor(() => expect(api.get.mock.calls.filter((c) => c[0] === 'rules')).toHaveLength(2));
  });
});
