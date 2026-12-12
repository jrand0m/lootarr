// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import Configuration from './Configuration.svelte';
import { applyText, exportName, onDefaults, statusItems } from './configuration';
import type { ConfigStatus } from '../../api/types';
import { appContextKey } from '../../context.svelte';
import { configStatusFailed, exportEnv, exportYaml } from '../../../lib/storybook/integration-fixtures';

function mount() {
  const handlers = new Map<string, () => void>();
  const api = {
    get: vi.fn(async () => configStatusFailed),
    text: vi.fn(async (_: string, q: { format: string }) => (q.format === 'env' ? exportEnv : exportYaml)),
  };
  const live = { on: (p: string, fn: () => void) => { handlers.set(p, fn); return () => handlers.delete(p); }, onreconnect: () => () => {} };
  render(Configuration, { context: new Map([[appContextKey, { api, live }]]) });
  return { api, emit: (type: string) => handlers.get(type)?.() };
}

describe('Configuration screen', () => {
  beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }));
  afterEach(() => vi.useRealTimers());

  it('shows the source, the failed last apply and the export with the variables it needs', async () => {
    const { api } = mount();
    await screen.findByText('The last change was not applied');
    expect(api.get).toHaveBeenCalledWith('config/status', undefined, expect.anything());
    expect(api.text).toHaveBeenCalledWith('config/export', { format: 'yaml', full: false });
    expect(await screen.findByText('Variables the export needs')).toBeTruthy();
    expect(screen.getAllByText('LOOTARR_SECRET_DOWNLOADCLIENTS_DOCKSIDE_APIKEY').length).toBeGreaterThan(0);
  });

  it('exports as env and with defaults on request', async () => {
    const { api } = mount();
    await screen.findByText('The last change was not applied');
    await fireEvent.click(screen.getByRole('radio', { name: /env/i }));
    await waitFor(() => expect(api.text).toHaveBeenLastCalledWith('config/export', { format: 'env', full: false }));
    await fireEvent.click(screen.getByRole('switch', { name: 'Include defaults' }));
    await waitFor(() => expect(api.text).toHaveBeenLastCalledWith('config/export', { format: 'env', full: true }));
  });

  it('reloads when the config is applied, fails to apply or an integration changes', async () => {
    const { api, emit } = mount();
    await screen.findByText('The last change was not applied');
    for (const type of ['config.applied', 'config.apply_failed', 'integration.changed']) {
      const before = api.get.mock.calls.length;
      emit(type);
      await vi.advanceTimersByTimeAsync(500);
      await waitFor(() => expect(api.get.mock.calls.length).toBe(before + 1));
    }
  });
});

describe('configuration view logic', () => {
  const applied: ConfigStatus['lastApply'] = { at: '2026-01-01T00:00:00Z', outcome: 'applied', eventId: '1', detail: { reason: 'file-changed', source: 'file' } };
  const file: ConfigStatus = { source: { kind: 'file', path: '/config/lootarr.yaml' }, warnings: [], lastApply: applied };

  it('words the last apply, or nothing before the first', () => {
    expect(applyText(file)).toBe('Applied after the file changed');
    expect(applyText({ ...file, lastApply: { ...applied, outcome: 'failed', detail: { reason: 'invalid', source: 'file' } } }))
      .toBe('Not applied: the file has an error; lootarr keeps the last good configuration');
    expect(applyText({ ...file, lastApply: undefined })).toBeUndefined();
  });

  it('lists the source, the file to copy, the last apply and how to change it', () => {
    const items = statusItems(file);
    expect(items.map((p) => p.key)).toEqual(['source', 'path', 'lastApply', 'how']);
    expect(items[1]).toMatchObject({ value: '/config/lootarr.yaml', mono: true, copy: true });
    expect(items[2]).toMatchObject({ value: 'Applied after the file changed', custom: true });
    expect(statusItems({ source: { kind: 'env' }, warnings: [] }).map((p) => p.key)).toEqual(['source', 'how']);
  });

  it('knows when nothing is set and names the export file', () => {
    expect(onDefaults({ source: { kind: '' }, warnings: [] })).toBe(true);
    expect(onDefaults({ source: { kind: 'defaults' }, warnings: [] })).toBe(true);
    expect(onDefaults(file)).toBe(false);
    expect(exportName('yaml')).toBe('lootarr.yaml');
    expect(exportName('env')).toBe('lootarr.env');
  });
});
