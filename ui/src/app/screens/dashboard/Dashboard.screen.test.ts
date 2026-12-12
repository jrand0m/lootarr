// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/svelte';
import Dashboard from './Dashboard.svelte';
import { appContextKey } from '../../context.svelte';

type Handler = () => void;
function mount(acted24h: number) {
  const handlers = new Map<string, Handler>();
  const api = {
    list: vi.fn(async () => []),
    page: vi.fn(async () => ({ items: [] })),
    get: vi.fn(async (path: string) => {
      if (path === 'rules') return { items: [], acted24h };
      throw new Error(path);
    }),
  };
  const live = { on: (p: string, fn: Handler) => { handlers.set(p, fn); return () => handlers.delete(p); }, onreconnect: () => () => {} };
  const movies = { rows: [], loaded: true, res: {}, ensure: () => {}, title: () => undefined };
  render(Dashboard, { context: new Map([[appContextKey, { api, live, movies, toasts: { push: vi.fn() }, navigate: vi.fn() }]]) });
  return { api, emit: (p: string) => handlers.get(p)?.() };
}

beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }));
afterEach(() => vi.useRealTimers());

describe('Dashboard', () => {
  it('shows the rule actions of the last day with a link to review them', async () => {
    mount(7);
    const link = await screen.findByRole('link', { name: /Review/ });
    expect(link.getAttribute('href')).toBe('#/activity/automation?tab=actions&since=24h');
    const tile = link.closest('section, article, div')!.parentElement!;
    await waitFor(() => expect(tile.textContent).toContain('Rule actions, 24 h'));
    expect(tile.textContent).toContain('7');
  });

  it('counts again when a rule acts', async () => {
    const { api, emit } = mount(1);
    await screen.findByRole('link', { name: /Review/ });
    const rules = () => api.get.mock.calls.filter((c) => c[0] === 'rules').length;
    expect(rules()).toBe(1);
    emit('rule.*');
    await vi.advanceTimersByTimeAsync(1000);
    expect(rules()).toBe(2);
  });
});
