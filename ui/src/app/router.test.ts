// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { isAccess, resolve } from './router';
import { settingsSections } from './screens/settings/sections';
import { areaLoaders } from './areas';
import { shellNav } from '../lib/components/templates/AppShell/AppShell.svelte';

describe('resolve', () => {
  it('maps the MVP routes to areas and screens', () => {
    expect(resolve('/')).toEqual({ area: 'dashboard', screen: 'dashboard', params: {} });
    expect(resolve('/setup')).toEqual({ area: 'access', screen: 'setup', params: {} });
    expect(resolve('/login')).toEqual({ area: 'access', screen: 'login', params: {} });
    expect(resolve('/library/movies')).toMatchObject({ area: 'library', screen: 'movies' });
    expect(resolve('/library/movies/add')).toMatchObject({ area: 'library', screen: 'add' });
    expect(resolve('/library/tv')).toMatchObject({ area: 'library', screen: 'series' });
    expect(resolve('/library/tv/add')).toMatchObject({ area: 'library', screen: 'addSeries' });
    expect(resolve('/wanted/missing')).toMatchObject({ area: 'wanted', screen: 'missing' });
    expect(resolve('/wanted/missing/tv')).toMatchObject({ area: 'wanted', screen: 'missingTv' });
    expect(resolve('/wanted/missing/music')).toMatchObject({ area: 'wanted', screen: 'missingMusic' });
    expect(resolve('/activity/queue')).toMatchObject({ area: 'activity', screen: 'queue' });
    expect(resolve('/activity/history')).toMatchObject({ area: 'activity', screen: 'history' });
    expect(resolve('/activity/blocklist')).toMatchObject({ area: 'activity', screen: 'blocklist' });
    expect(resolve('/activity/torrents')).toMatchObject({ area: 'activity', screen: 'torrents' });
    expect(resolve('/activity/automation')).toMatchObject({ area: 'activity', screen: 'automation' });
    expect(resolve('/activity/automation/runs/12')).toEqual({ area: 'activity', screen: 'automationRun', params: { id: '12' } });
    expect(resolve('/settings/automation')).toMatchObject({ area: 'settings', screen: 'automation' });
    expect(resolve('/system/health')).toMatchObject({ area: 'system', screen: 'health' });
    expect(resolve('/system/tasks')).toMatchObject({ area: 'system', screen: 'tasks' });
    expect(resolve('/system/logs')).toMatchObject({ area: 'system', screen: 'logs' });
    expect(resolve('/system/backups')).toMatchObject({ area: 'system', screen: 'backups' });
    expect(resolve('/system/federation')).toMatchObject({ area: 'system', screen: 'federation' });
    expect(resolve('/system/about')).toMatchObject({ area: 'system', screen: 'about' });
    expect(resolve('/settings/general')).toMatchObject({ area: 'settings', screen: 'general' });
    expect(resolve('/settings/plugins')).toMatchObject({ area: 'settings', screen: 'plugins' });
    expect(resolve('/settings/profiles')).toMatchObject({ area: 'settings', screen: 'profiles' });
    expect(resolve('/settings/custom-formats')).toMatchObject({ area: 'settings', screen: 'custom-formats' });
    expect(resolve('/settings/download-clients')).toMatchObject({ area: 'settings', screen: 'downloadClients' });
    expect(resolve('/settings/download-clients/harbourbox')).toEqual({ area: 'settings', screen: 'downloadClient', params: { key: 'harbourbox' } });
    expect(resolve('/settings/connections')).toMatchObject({ area: 'settings', screen: 'connections' });
    expect(resolve('/settings/connections/notifications.phone')).toEqual({ area: 'settings', screen: 'connection', params: { id: 'notifications.phone' } });
    expect(resolve('/settings/metadata')).toMatchObject({ area: 'settings', screen: 'metadata' });
    expect(resolve('/settings/metadata/tmdb')).toEqual({ area: 'settings', screen: 'metadata', params: { key: 'tmdb' } });
    expect(resolve('/settings/import')).toMatchObject({ area: 'settings', screen: 'import' });
    expect(resolve('/settings/configuration')).toMatchObject({ area: 'settings', screen: 'configuration' });
  });

  it('reads path params and tolerates a trailing slash', () => {
    expect(resolve('/library/movies/42')).toEqual({ area: 'library', screen: 'movie', params: { id: '42' } });
    expect(resolve('/library/movies/42/')).toEqual({ area: 'library', screen: 'movie', params: { id: '42' } });
    expect(resolve('/library/tv/7')).toEqual({ area: 'library', screen: 'show', params: { id: '7' } });
    expect(resolve('/library/music')).toMatchObject({ area: 'library', screen: 'artists' });
    expect(resolve('/library/books')).toMatchObject({ area: 'library', screen: 'authors' });
    expect(resolve('/library/books/add')).toMatchObject({ screen: 'addBook' });
    expect(resolve('/library/books/works/3')).toEqual({ area: 'library', screen: 'work', params: { id: '3' } });
    expect(resolve('/library/books/imports/7')).toEqual({ area: 'library', screen: 'bookImport', params: { id: '7' } });
    expect(resolve('/library/books/2')).toEqual({ area: 'library', screen: 'author', params: { id: '2' } });
    expect(resolve('/settings/metadata/books')).toMatchObject({ area: 'settings', screen: 'metadata-books' });
    expect(resolve('/library/music/add')).toMatchObject({ area: 'library', screen: 'addArtist' });
    expect(resolve('/library/music/3')).toEqual({ area: 'library', screen: 'artist', params: { id: '3' } });
    expect(resolve('/library/music/albums/9')).toEqual({ area: 'library', screen: 'album', params: { id: '9' } });
    expect(resolve('/settings/plugins/indexers.knaben')).toEqual({ area: 'settings', screen: 'plugins', params: { id: 'indexers.knaben' } });
    expect(resolve('/settings/plugins/modules')).toEqual({ area: 'settings', screen: 'modules', params: {} });
    expect(resolve('/settings/plugins/modules/harbourdl')).toEqual({ area: 'settings', screen: 'module', params: { id: 'harbourdl' } });
    expect(resolve('/settings/plugins/catalogue')).toEqual({ area: 'settings', screen: 'catalogue', params: {} });
  });

  it('redirects area roots to their first screen', () => {
    expect(resolve('/library')).toEqual({ redirect: '/library/movies' });
    expect(resolve('/settings')).toEqual({ redirect: '/settings/general' });
    expect(resolve('/system')).toEqual({ redirect: '/system/health' });
    expect(resolve('/wanted')).toEqual({ redirect: '/wanted/missing' });
    expect(resolve('/activity')).toEqual({ redirect: '/activity/queue' });
  });

  it('marks known later screens and unknown paths', () => {
    expect(resolve('/wanted/elsewhere')).toEqual({ later: '/wanted/elsewhere' });
    expect(resolve('/nowhere')).toBeNull();
  });

  it('serves every Wanted screen the nav links to', () => {
    expect(resolve('/wanted/cutoff')).toEqual({ area: 'wanted', screen: 'cutoff', params: {} });
    expect(resolve('/wanted/cutoff/tv')).toEqual({ area: 'wanted', screen: 'cutoffTv', params: {} });
    expect(resolve('/wanted/cutoff/music')).toEqual({ area: 'wanted', screen: 'cutoffMusic', params: {} });
    expect(resolve('/wanted/calendar')).toEqual({ area: 'wanted', screen: 'calendar', params: {} });
    const wanted = shellNav(['tv', 'movie', 'music']).find((a) => a.path === '/wanted');
    for (const link of wanted?.children ?? []) expect(resolve(link.path), link.path).toMatchObject({ area: 'wanted' });
    expect(wanted?.children?.length).toBe(3);
  });

  it('serves the search screens and nothing else under search', () => {
    expect(resolve('/search')).toEqual({ area: 'search', screen: 'releases', params: {} });
    expect(resolve('/search/parse')).toEqual({ area: 'search', screen: 'parse', params: {} });
    expect(resolve('/search/x')).toBeNull();
  });

  it('opens a built screen for every System link', () => {
    const system = shellNav(['tv']).find((a) => a.path === '/system');
    expect(system?.children?.length).toBeGreaterThan(0);
    for (const link of system?.children ?? []) expect(resolve(link.path), link.path).toHaveProperty('screen');
  });

  it('resolves every settings sidebar entry to a screen; other unbuilt settings paths stay later', () => {
    for (const s of settingsSections()) {
      const path = s.href.replace(/^#/, '');
      expect(resolve(path), path).toMatchObject({ area: 'settings' });
    }
    expect(resolve('/settings/ui')).toEqual({ later: '/settings/ui' });
  });

  it('knows the access screens', () => {
    expect(isAccess('/login')).toBe(true);
    expect(isAccess('/setup')).toBe(true);
    expect(isAccess('/')).toBe(false);
  });
});

describe('areaLoaders', () => {
  it('loads every area as a module with the screens the table names', async () => {
    const screens: Record<string, string[]> = {
      access: ['setup', 'login'], dashboard: ['dashboard'], library: ['movies', 'add', 'movie', 'series', 'addSeries', 'show'], wanted: ['missing', 'missingTv', 'cutoff', 'cutoffTv', 'cutoffMusic', 'calendar'],
      activity: ['queue', 'history', 'blocklist'], system: ['health', 'tasks', 'logs', 'backups', 'federation', 'migration', 'about'],
      settings: ['general', 'plugins', 'automation', 'downloadClients', 'downloadClient', 'connections', 'connection', 'metadata', 'import', 'configuration'],
      search: ['releases', 'parse'],
    };
    for (const [area, names] of Object.entries(screens)) {
      const mod = await areaLoaders[area as keyof typeof areaLoaders]();
      for (const n of names) expect(mod.screens[n], `${area}/${n}`).toBeTypeOf('function');
    }
  }, 30_000); // cold-transforms every screen of the app; slow under a full parallel run
});

describe('library navigation', () => {
  it('opens a screen for every Library link', async () => {
    const { shellNav } = await import('../lib/components/templates/AppShell/AppShell.svelte');
    const links = shellNav(['tv', 'movie', 'music', 'book']).find((a) => a.path === '/library')!.children!.map((l) => l.path);
    expect(links).toContain('/library/recycle');
    expect(links).toContain('/library/unmapped');
    expect(links).toContain('/library/books');
    const mod = await areaLoaders.library();
    for (const path of links) {
      const r = resolve(path);
      expect(r, path).toMatchObject({ area: 'library' });
      expect(mod.screens[(r as { screen: string }).screen], path).toBeTypeOf('function');
    }
  }, 30_000);
});
