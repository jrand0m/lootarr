// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import Migration from './Migration.svelte';
import { appContextKey } from '../../context.svelte';
import type { ConfiguredSource } from '../../migration';

const configured: ConfiguredSource[] = [
  { name: 'tv', app: 'sonarr', url: 'http://sonarr:8989',
    managedBy: { url: { key: 'migration.sources.tv.url', kind: 'env', name: 'LOOTARR_MIGRATION_SOURCES_TV_URL' },
      apiKey: { key: 'migration.sources.tv.apiKey', kind: 'env', name: 'LOOTARR_MIGRATION_SOURCES_TV_APIKEY' } } },
  { name: 'movies', app: 'radarr', url: 'http://radarr:7878', managedBy: {} },
];

function mount(sources: ConfiguredSource[] = configured) {
  const requests: { path: string; body: unknown }[] = [];
  const streamed: unknown[] = [];
  const api = {
    list: vi.fn(async (path: string) => (path === 'migration/sources' ? sources : [])),
    request: vi.fn(async (_m: string, path: string, o: { body: unknown }) => {
      requests.push({ path, body: o.body });
      if (path === 'migration/check/paths') return { roots: [], sources: [] };
      return { app: 'sonarr', state: 'reachable', name: 'Sonarr', version: '4.0.20', supported: '3.x to 4.x' };
    }),
    put: vi.fn(async () => ({})),
    postStream: vi.fn(async function* (_p: string, body: unknown) { streamed.push(body); }),
  };
  const live = { on: () => () => {}, onreconnect: () => () => {} };
  const status = { data: { configSource: { kind: 'env' } }, load: vi.fn() };
  render(Migration, { context: new Map([[appContextKey, { api, live, status, toasts: { push: vi.fn() } }]]) });
  return { api, requests, streamed };
}

describe('Migration sources step', () => {
  it('lists configured sources first with their address, "Set from config" and where each is set', async () => {
    mount();
    await screen.findByText('http://sonarr:8989');
    expect(screen.getAllByText('Set from config')).toHaveLength(2);
    const locks = [...document.querySelectorAll('[title^="Managed by"]')].map((e) => e.getAttribute('title'));
    expect(locks).toContain('Managed by migration.sources.tv.apiKey via environment variable LOOTARR_MIGRATION_SOURCES_TV_APIKEY');
    expect(locks).toContain('Managed by migration.sources.tv.url via environment variable LOOTARR_MIGRATION_SOURCES_TV_URL');
    expect(locks.some((l) => l?.startsWith('Managed by migration.sources.movies.apiKey'))).toBe(true);
    expect((screen.getByRole('checkbox', { name: /Read from tv/ }) as HTMLInputElement).checked).toBe(true);
    // the typed sources are still offered
    expect(screen.getByRole('checkbox', { name: 'Read from Sonarr' })).toBeTruthy();
    // the page never has a key to show: no input holds one
    expect([...document.querySelectorAll('input')].filter((i) => i.type === 'password' && i.value)).toEqual([]);
  });

  it('checks each configured source on the server by name at once, and again on Test', async () => {
    const { requests } = mount();
    await waitFor(() => expect(requests.filter((r) => r.path === 'migration/check/source')).toHaveLength(2));
    expect(requests.map((r) => r.body)).toEqual(expect.arrayContaining([{ source: 'tv' }, { source: 'movies' }]));
    expect((await screen.findAllByText(/Sonarr 4\.0\.20/)).length).toBeGreaterThan(0);
    await fireEvent.click(screen.getByRole('button', { name: 'Test the tv source' }));
    await waitFor(() => expect(requests.filter((r) => (r.body as { source?: string }).source === 'tv')).toHaveLength(2));
  });

  it('plans with configured sources by name', async () => {
    const { streamed } = mount();
    await screen.findByText('http://sonarr:8989');
    await fireEvent.click(screen.getByRole('checkbox', { name: /Read from movies/ }));
    await fireEvent.click(screen.getByRole('button', { name: 'Continue' }));
    await fireEvent.click(await screen.findByRole('button', { name: 'Continue' }));
    await waitFor(() => expect(streamed).toHaveLength(1));
    expect((streamed[0] as { sources: unknown[] }).sources).toEqual([{ source: 'tv' }]);
  });

  it('shows only the typed sources when the config names none', async () => {
    const { api } = mount([]);
    await waitFor(() => expect(api.list).toHaveBeenCalledWith('migration/sources', undefined, expect.anything()));
    expect(screen.queryByText('Set from config')).toBeNull();
    expect(screen.getByRole('checkbox', { name: 'Read from Sonarr' })).toBeTruthy();
  });
});
