// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/svelte';
import About from './About.svelte';
import { appContextKey } from '../../context.svelte';
import { ApiError } from '../../api/client';
import type { RestoreRecord } from '../../api/types';

function mount(restore: RestoreRecord | Error) {
  const api = { get: vi.fn(async () => { if (restore instanceof Error) throw restore; return restore; }) };
  const status = { data: { version: '0.17.0', build: { version: '0.17.0' } }, load: vi.fn(), retry: vi.fn() };
  render(About, { context: new Map([[appContextKey, { api, status }]]) });
  return api;
}
const record = (o: Partial<RestoreRecord>): RestoreRecord => ({ state: 'done', archive: 'lootarr-20261201T031500Z-scheduled.tar.gz', requestedAt: '2026-12-08T11:00:00Z', requestedBy: 'user', ...o });

describe('System › About', () => {
  it('shows the last restore with the archive holding the data before it', async () => {
    const api = mount(record({ finishedAt: '2026-12-08T11:05:00Z', beforeArchive: 'lootarr-20261208T110500Z-pre-restore.tar.gz' }));
    expect(await screen.findByText(/^Restored from lootarr-20261201T031500Z-scheduled\.tar\.gz at /)).toBeTruthy();
    expect(screen.getByText('lootarr-20261208T110500Z-pre-restore.tar.gz')).toBeTruthy();
    expect(api.get).toHaveBeenCalledWith('system/backups/restore', undefined, expect.anything());
  });

  it('leaves the section out while a restore only waits for the restart', async () => {
    const api = mount(record({ state: 'pending' }));
    await waitFor(() => expect(api.get).toHaveBeenCalled());
    expect(screen.queryByText('Last restore')).toBeNull();
  });

  it('leaves the section out when lootarr was never restored', async () => {
    const api = mount(new ApiError(404, { code: 'no_restore', message: 'no restore' }));
    await waitFor(() => expect(api.get).toHaveBeenCalled());
    expect(screen.getByText('This build')).toBeTruthy();
    expect(screen.queryByText('Last restore')).toBeNull();
  });
});
