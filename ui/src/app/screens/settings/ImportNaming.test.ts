// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/svelte';
import ImportNaming from './ImportNaming.svelte';
import { appContextKey } from '../../context.svelte';
import type { NamingView } from '../../api/types';
import { namingView } from '../../../lib/storybook/integration-fixtures';

function mount(view: NamingView = namingView) {
  const handlers = new Map<string, () => void>();
  const api = { get: vi.fn(async () => view) };
  const live = { on: (p: string, fn: () => void) => { handlers.set(p, fn); return () => handlers.delete(p); }, onreconnect: () => () => {} };
  render(ImportNaming, { context: new Map([[appContextKey, { api, live }]]) });
  return { api, emit: (type: string) => handlers.get(type)?.() };
}

describe('Import & naming screen', () => {
  beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }));
  afterEach(() => vi.useRealTimers());

  it('shows each kind the server lists with its templates, the config lock and live examples', async () => {
    const { api } = mount();
    await screen.findAllByText('The Long Haul - S01E03 - Night Crossing.mkv');
    expect(api.get).toHaveBeenCalledWith('naming/examples', undefined, expect.anything());
    expect(screen.getAllByText('Dockside Story (2019) Bluray-1080p.mkv').length).toBeGreaterThan(0);
    expect(screen.getByRole('heading', { name: /TV/ })).toBeTruthy();
    expect(screen.queryByRole('heading', { name: /Music/ })).toBeNull();
    expect(screen.getAllByText('Set in the config file').length).toBe(1);
  });

  it('lists the import facts with the recycle rule modes', async () => {
    mount();
    await screen.findByText('Hard link, else copy');
    expect(screen.getByText('.nfo, .srt')).toBeTruthy();
    expect(screen.getByText('7 days')).toBeTruthy();
    expect(screen.getByText('Recycled files wait 7 days')).toBeTruthy();
  });

  it('reloads when the config, a media kind or an integration changes', async () => {
    const { api, emit } = mount();
    await screen.findByText('Hard link, else copy');
    for (const type of ['config.applied', 'mediakind.mode_changed', 'integration.changed']) {
      const before = api.get.mock.calls.length;
      emit(type);
      await vi.advanceTimersByTimeAsync(500);
      await waitFor(() => expect(api.get.mock.calls.length).toBe(before + 1));
    }
  });
});
