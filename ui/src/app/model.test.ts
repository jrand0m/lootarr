// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { actorLabel, availableAt, indexerTrouble, noGrabAction, integrationName, integrationType, nothingAdded, eventDetail, eventSubject, eventView, isAvailable, isWaiting, movieStatus, needsAttention, parseEnvExport, queuedMovieIds, settingsFor, toQueueCard, waitingText } from './model';
import { applyList, facetCounts } from './list';
import type { Download, IntegrationHealth, Movie } from './api/types';
import { instanceView, toSchemaField } from './screens/settings/plugin-form';

const movie = (o: Partial<Movie> = {}): Movie => ({
  id: 1, tmdbId: 603, title: 'The Matrix', year: 1999, monitored: true, minAvailability: 'released', profileKey: 'hd1080p',
  rootFolder: '/m', path: '/m/The Matrix (1999)', addedAt: '2026-11-01T00:00:00Z', ...o,
});
const NOW = Date.parse('2026-11-22T12:00:00Z');

describe('availability', () => {
  it('follows the minimum availability rules', () => {
    expect(availableAt(movie({ minAvailability: 'announced' }))).toBe(0);
    expect(availableAt(movie({ minAvailability: 'inCinemas', inCinemas: '2026-12-01T00:00:00Z' }))).toBe(Date.parse('2026-12-01T00:00:00Z'));
    expect(availableAt(movie({ digital: '2026-12-10T00:00:00Z', physical: '2026-12-05T00:00:00Z' }))).toBe(Date.parse('2026-12-05T00:00:00Z'));
    expect(availableAt(movie({ inCinemas: '2026-01-01T00:00:00Z' }))).toBe(Date.parse('2026-01-01T00:00:00Z') + 90 * 86_400_000);
    expect(availableAt(movie({ year: 2026 }))).toBe(Date.UTC(2027, 0, 1));
    expect(availableAt(movie({ year: 0 }))).toBeUndefined();
    expect(isAvailable(movie(), NOW)).toBe(true);
    expect(isAvailable(movie({ year: 2026 }), NOW)).toBe(false);
  });
});

describe('movieStatus', () => {
  it('reads on disk, queued, missing and not available', () => {
    const q = new Set([2]);
    expect(movieStatus(movie({ fileId: 9 }), NOW, q)).toBe('cutoff-met');
    expect(movieStatus(movie({ id: 2 }), NOW, q)).toBe('queued');
    expect(movieStatus(movie(), NOW, q)).toBe('missing');
    expect(movieStatus(movie({ year: 2027 }), NOW, q)).toBe('not-available');
  });
});

const dl = (o: Partial<Download> = {}): Download => ({
  id: 5, downloader: 'qbit', downloadId: 'h', protocol: 'torrent', kind: 'movie', grabId: 1, title: 'The.Matrix.1999.1080p', state: 'downloading',
  links: [{ item: { kind: 'movie', id: 1 }, status: 'pending' }], progress: 0.4, size: 1e9, downloaded: 4e8, speed: 2e6, eta: 300, seeders: 3, peers: 4,
  category: 'movies', held: false, addedAt: '2026-11-22T10:00:00Z', ...o,
});

describe('queue mapping', () => {
  it('collects movie ids of live downloads', () => {
    expect([...queuedMovieIds([dl(), dl({ id: 6, state: 'imported', links: [{ item: { kind: 'movie', id: 2 }, status: 'imported' }] })])]).toEqual([1]);
  });
  it('builds a queue card titled by the item with the release below', () => {
    const c = toQueueCard(dl(), (id) => (id === 1 ? 'The Matrix' : undefined));
    expect(c).toMatchObject({ id: '5', title: 'The Matrix', subtitle: 'The.Matrix.1999.1080p', state: 'downloading', progress: 0.4, eta: 300, href: '#/library/movies/1' });
    expect(toQueueCard(dl({ links: null, eta: 0 }), () => undefined)).toMatchObject({ title: 'The.Matrix.1999.1080p', subtitle: undefined, eta: undefined });
  });
  it('carries why a download is stuck', () => {
    const attention = { reason: 'unlinked' as const, message: 'Not linked', assignable: true };
    expect(toQueueCard(dl({ attention }), () => undefined).attention).toEqual(attention);
  });
  it('names a TV download by its episodes, never by a movie with the same id', () => {
    const links = Array.from({ length: 10 }, (_, i) => ({ item: { kind: 'tv' as const, id: i + 1 }, status: 'pending' }));
    const d = dl({ kind: 'tv', title: 'Example.Show.S01.1080p', links });
    expect(toQueueCard(d, () => 'The Matrix')).toMatchObject({ title: '10 episodes', subtitle: 'Example.Show.S01.1080p', kind: 'tv', href: undefined });
    expect(toQueueCard(d, () => 'The Matrix', (ids) => `Example Show · S01 · ${ids.length} episodes`).title).toBe('Example Show · S01 · 10 episodes');
  });
  it('lets TV links win over a movie link in the same download', () => {
    const links = [{ item: { kind: 'movie' as const, id: 1 }, status: 'pending' }, { item: { kind: 'tv' as const, id: 9 }, status: 'pending' }];
    expect(toQueueCard(dl({ kind: '' as Download['kind'], links }), () => 'The Matrix', () => undefined))
      .toMatchObject({ title: '1 episode', kind: 'tv', href: undefined });
  });
  it('keeps the release as title and still links the movie when its title is unknown', () => {
    expect(toQueueCard(dl({ kind: '' as Download['kind'] }), () => undefined))
      .toMatchObject({ title: 'The.Matrix.1999.1080p', subtitle: undefined, kind: 'movie', href: '#/library/movies/1' });
  });
  it('treats an empty item or episode title like a missing one', () => {
    expect(toQueueCard(dl(), () => '')).toMatchObject({ title: 'The.Matrix.1999.1080p', subtitle: undefined });
    const links = [{ item: { kind: 'tv' as const, id: 9 }, status: 'pending' }];
    expect(toQueueCard(dl({ kind: 'tv', links }), () => undefined, () => '').title).toBe('1 episode');
  });
  it('hides progress of a queued download of unknown size and blanks empty numbers', () => {
    const c = toQueueCard(dl({ state: 'queued', size: 0, downloaded: 0, speed: 0, eta: -1, statusReason: '', held: true }), () => 'The Matrix');
    expect(c).toMatchObject({ state: 'queued', held: true, progress: undefined, size: undefined, downloaded: undefined, speed: undefined, eta: undefined, reason: undefined });
    expect(toQueueCard(dl({ state: 'queued', statusReason: 'waiting for a slot' }), () => 'The Matrix')).toMatchObject({ progress: 0.4, reason: 'waiting for a slot' });
    expect(toQueueCard(dl({ eta: 1 }), () => 'The Matrix').eta).toBe(1);
  });
});

describe('events', () => {
  it('labels events and their subject', () => {
    const ev = { eventId: 'x', type: 'import.completed', occurredAt: '', actor: 'automation', items: [{ ref: { kind: 'movie' as const, id: 1 }, title: 'The Matrix' }] };
    expect(eventView(ev)).toEqual({ label: 'Imported', family: 'importOutcome', value: 'imported' });
    expect(eventSubject(ev)).toBe('The Matrix');
    const h = { eventId: 'y', type: 'health.changed', occurredAt: '', actor: 'system', data: { to: 'action_needed', ref: { type: 'metadata', key: 'tmdb' } } };
    expect(eventView(h)).toMatchObject({ family: 'health', value: 'action_needed', label: 'Health: action needed' });
    expect(eventView({ ...h, type: 'mediakind.mode_changed', data: { kind: 'movie', from: 'active', to: 'shadow' } }))
      .toEqual({ label: 'movie mode: shadow', family: 'kindMode', value: 'shadow' });
    expect(eventView({ ...h, type: 'decision.shadowed', data: {} })).toMatchObject({ family: 'kindMode', value: 'shadow' });
    expect(eventSubject(h)).toBe('tmdb');
  });
  it('words plugin module changes', () => {
    const ev = (data: Record<string, unknown>) => ({ eventId: 'p', type: 'plugin.changed', occurredAt: '', actor: 'user', data });
    const up = ev({ action: 'updated', id: 'harbourdl', version: '1.3.0', previous: '1.2.0', sha256: 'ab', source: 'catalogue' });
    expect(eventView(up)).toEqual({ label: 'Plugin updated', family: 'check', value: 'pass' });
    expect(eventSubject(up)).toBe('harbourdl');
    expect(eventDetail(up)).toBe('1.3.0 (was 1.2.0) · from the catalogue');
    expect(eventView(ev({ action: 'installed', id: 'x', version: '1.0.0' })).label).toBe('Plugin installed');
    expect(eventView(ev({ action: 'rolledback', id: 'x', version: '1.0.0' })).label).toBe('Plugin rolled back');
    const gone = ev({ action: 'uninstalled', id: 'x', version: '1.0.0', source: 'file' });
    expect(eventView(gone)).toEqual({ label: 'Plugin uninstalled', family: 'download', value: 'removed' });
    expect(eventDetail(gone)).toBe('1.0.0 · from a file');
    expect(eventDetail(ev({ action: 'installed', id: 'x', version: '1.0.0', previous: '' }))).toBe('1.0.0');
    expect(eventDetail(ev({ action: 'installed', id: 'x', version: '1.0.0', previous: 1 }))).toBe('1.0.0');
  });
  it('words a downplay', () => {
    const ev = { eventId: 'd', type: 'queue.downplayed', occurredAt: '', actor: 'user',
      data: { dryRun: false, thresholdKiB: 500, downplayed: 3, promoted: 2, clients: [],
        title: 'Downplayed 3 · moved up 2', message: 'downplayed 3, moved up 2 (below 500 KiB/s)' } };
    expect(eventView(ev)).toEqual({ label: 'Downplayed the stalled', family: 'downloadModifier', value: 'downplayed' });
    expect(eventSubject(ev)).toBe('Downplayed 3 · moved up 2');
    expect(eventDetail(ev)).toBe('downplayed 3, moved up 2 (below 500 KiB/s)');
  });
  it('words a bundled search', () => {
    const ev = { eventId: 'b', type: 'search.bundled', occurredAt: '', actor: 'automation',
      items: [{ ref: { kind: 'tv' as const, variant: 'series', id: 7 }, title: 'The Show' }],
      data: { items: 12, seasons: [19, 23, 30], searches: 6, indexers: 2, withoutStored: 12, sent: 1, stored: 11, message: 'Seasons 19, 23, 30 · 1 search sent, 11 answered from stored results (12 without)' } };
    expect(eventView(ev)).toEqual({ label: 'Searched together', family: 'source', value: 'ok' });
    expect(eventSubject(ev)).toBe('The Show');
    expect(eventDetail(ev)).toBe('Seasons 19, 23, 30 · 1 search sent, 11 answered from stored results (12 without)');
  });
  it('treats an empty subject like a missing one', () => {
    const ev = (type: string, data: Record<string, unknown>) => ({ eventId: 'e', type, occurredAt: '', actor: 'system', data });
    expect(eventSubject(ev('plugin.changed', { action: 'installed', id: '', version: '1.0.0' }))).toBe('plugin.changed');
    expect(eventSubject(ev('grab.sent', { release: { title: '' }, title: 'Fallback' }))).toBe('Fallback');
    expect(eventSubject(ev('grab.sent', { release: { title: '' }, title: '' }))).toBe('grab.sent');
  });
  it('falls back for unknown and incomplete events', () => {
    const ev = (type: string, data?: Record<string, unknown>) => ({ eventId: 'u', type, occurredAt: '', actor: 'system', data });
    expect(eventView(ev('health.changed'))).toEqual({ label: 'Health: OK', family: 'health', value: 'ok' });
    expect(eventView(ev('health.changed', { to: 'backed_off' })).label).toBe('Health: waiting (rate limit)');
    expect(eventView(ev('health.changed', { to: 'sideways' }))).toEqual({ label: 'Health: sideways', family: 'health', value: 'sideways' });
    expect(eventView(ev('mediakind.mode_changed'))).toEqual({ label: 'Kind mode: active', family: 'kindMode', value: 'active' });
    expect(eventView(ev('plugin.changed', { action: 'teleported' }))).toEqual({ label: 'Plugin changed', family: 'check', value: 'pass' });
    expect(eventView(ev('plugin.changed'))).toEqual({ label: 'Plugin changed', family: 'check', value: 'pass' });
    expect(eventView(ev('something.new'))).toEqual({ label: 'something.new', family: 'check', value: 'pending' });
  });
  it('names the subject from the integration, release or event type', () => {
    const ev = (type: string, data?: Record<string, unknown>) => ({ eventId: 's', type, occurredAt: '', actor: 'system', data });
    expect(eventSubject(ev('config.drifted', { ref: { type: 'config', key: 'source' } }))).toBe('Configuration source');
    expect(eventSubject(ev('grab.failed', { ref: { type: 'indexer' }, release: { title: 'Alien.1979.1080p' }, title: 'other' }))).toBe('Alien.1979.1080p');
    expect(eventSubject(ev('payload.rejected', { title: 'Brazil.1985.720p' }))).toBe('Brazil.1985.720p');
    expect(eventSubject(ev('plugin.changed', { id: 42 }))).toBe('plugin.changed');
    expect(eventSubject(ev('config.applied'))).toBe('config.applied');
    expect(eventSubject({ ...ev('grab.sent'), items: [] })).toBe('grab.sent');
  });
  it('lists item titles unless every item is one of several episodes', () => {
    const base = { eventId: 'i', type: 'grab.sent', occurredAt: '', actor: 'automation' };
    const ep = (n: number) => ({ ref: { kind: 'tv' as const, id: n }, title: `Example Show S01E0${n}`, series: 'Example Show' });
    expect(eventSubject({ ...base, items: [ep(1)] })).toBe('Example Show S01E01');
    expect(eventSubject({ ...base, items: [ep(1), ep(2), { ref: { kind: 'movie' as const, id: 3 }, title: 'Alien' }] })).toBe('Example Show S01E01, Example Show S01E02, Alien');
    expect(eventSubject({ ...base, items: [ep(1), { ref: { kind: 'tv' as const, id: 7, variant: 'series' }, title: 'Example Show' }] })).toBe('Example Show S01E01, Example Show');
  });
  it('details an event from its message, reason, release and path', () => {
    const ev = (type: string, data?: Record<string, unknown>) => ({ eventId: 'd', type, occurredAt: '', actor: 'system', data });
    expect(eventDetail(ev('import.blocked', { message: 'no match', reason: 'sample', release: { title: 'Alien.1979' }, path: '/dl/alien' })))
      .toBe('no match · sample · Alien.1979 · /dl/alien');
    expect(eventDetail(ev('import.failed', { message: '', reason: 3, path: '/dl/x' }))).toBe('/dl/x');
    expect(eventDetail(ev('config.applied'))).toBeUndefined();
    expect(eventDetail(ev('plugin.changed', {}))).toBeUndefined();
    expect(eventDetail(ev('plugin.changed', { source: 'file' }))).toBe('from a file');
  });
  it('names who acted', () => {
    expect(actorLabel('user')).toBe('You');
    expect(actorLabel('automation')).toBe('Automation');
    expect(actorLabel('system')).toBe('lootarr');
    expect(actorLabel('plugin:harbourdl')).toBe('Plugin harbourdl');
    expect(actorLabel('import:radarr')).toBe('Imported from radarr');
    expect(actorLabel('rule:7')).toBe('Rule');
    expect(actorLabel('mcp')).toBe('mcp');
    expect(actorLabel('')).toBe('—');
  });
  it('summarises a season of episodes in one line', () => {
    const items = [1, 2, 3].map((n) => ({ ref: { kind: 'tv' as const, id: n }, title: `Example Show S01E0${n}`, series: 'Example Show' }));
    expect(eventSubject({ eventId: 'z', type: 'grab.sent', occurredAt: '', actor: 'automation', items })).toBe('Example Show · S01 · 3 episodes');
  });
});

describe('parseEnvExport', () => {
  it('reads list and map entries after a plain base value of the same field', () => {
    const v = parseEnvExport([
      'LOOTARR_NOTIFICATIONS_NTFY_TYPE=ntfy', 'LOOTARR_NOTIFICATIONS_NTFY_URLS=x', 'LOOTARR_NOTIFICATIONS_NTFY_URLS_0=ntfy://a',
      'LOOTARR_DOWNLOADCLIENTS_QBIT_TYPE=qbittorrent', 'LOOTARR_DOWNLOADCLIENTS_QBIT_CATEGORIES=x', 'LOOTARR_DOWNLOADCLIENTS_QBIT_CATEGORIES_MOVIE=movies',
    ].join('\n'));
    expect(v.instances.find((i) => i.key === 'ntfy')!.values.urls).toEqual(['ntfy://a']);
    expect(v.instances.find((i) => i.key === 'qbit')!.values.categories).toEqual({ movie: 'movies' });
    const mixed = parseEnvExport(['LOOTARR_DOWNLOADCLIENTS_QBIT_CATEGORIES_0=a', 'LOOTARR_DOWNLOADCLIENTS_QBIT_CATEGORIES_TV=tv'].join('\n'));
    expect(mixed.instances[0].values.categories).toEqual({ tv: 'tv' });
  });
  it('reads kinds, root folders, instances and secret references', () => {
    const v = parseEnvExport([
      '# comment', 'LOOTARR_SERVER_ADDRESS=127.0.0.1:8090', 'LOOTARR_MEDIAKINDS_MUSIC_MODE=shadow', 'LOOTARR_MEDIAKINDS_BOOK_MODE=disabled',
      'LOOTARR_ROOTFOLDERS_0_PATH=/data/movies', 'LOOTARR_ROOTFOLDERS_0_KIND=movie',
      'LOOTARR_INDEXERS_KNABEN_TYPE=torznab', 'LOOTARR_INDEXERS_KNABEN_NAME=Knaben', 'LOOTARR_INDEXERS_KNABEN_URL=http://x/api',
      'LOOTARR_INDEXERS_KNABEN_APIKEY=', 'LOOTARR_INDEXERS_KNABEN_PRIORITY=10',
      'LOOTARR_NOTIFICATIONS_NTFY_URLS_0=ntfy://a', 'LOOTARR_NOTIFICATIONS_NTFY_URLS_1=ntfy://b',
      'LOOTARR_DOWNLOADCLIENTS_QBIT_CATEGORIES_MOVIE=movies',
    ].join('\n'));
    expect(v.kinds).toEqual({ music: 'shadow', book: 'disabled' });
    expect(v.rootFolders).toEqual([{ path: '/data/movies', kind: 'movie' }]);
    expect(v.server['server.address']).toBe('127.0.0.1:8090');
    const k = v.instances.find((i) => i.key === 'knaben')!;
    expect(k).toMatchObject({ section: 'indexers', plugin: 'torznab', name: 'Knaben', values: { url: 'http://x/api', priority: '10' } });
    expect(k.secrets).toEqual({ apikey: 'LOOTARR_SECRET_INDEXERS_KNABEN_APIKEY' });
    expect(v.instances.find((i) => i.key === 'ntfy')!.values.urls).toEqual(['ntfy://a', 'ntfy://b']);
    expect(v.instances.find((i) => i.key === 'qbit')!.values.categories).toEqual({ movie: 'movies' });
    const mixed = parseEnvExport(['LOOTARR_DOWNLOADCLIENTS_QBIT_CATEGORIES_0=a', 'LOOTARR_DOWNLOADCLIENTS_QBIT_CATEGORIES_TV=tv'].join('\n'));
    expect(mixed.instances[0].values.categories).toEqual({ tv: 'tv' });
    expect(v.mcp).toEqual({ enabled: false, scope: 'read', tools: [] });
  });

  it('reads the assistant endpoint settings', () => {
    const v = parseEnvExport(['LOOTARR_MCP_ENABLED=true', 'LOOTARR_MCP_SCOPE=write', 'LOOTARR_MCP_RATELIMIT=30',
      'LOOTARR_MCP_TOOLS_0=find_media', 'LOOTARR_MCP_TOOLS_1=request_status', 'LOOTARR_MCP_TOOLS=', 'LOOTARR_MCP_ALLOWEDORIGINS_0=http://x'].join('\n'));
    expect(v.mcp).toEqual({ enabled: true, scope: 'write', rateLimit: 30, tools: ['find_media', 'request_status'] });
  });

  it('reads only LOOTARR_ lines; the previous project prefix is another variable', () => {
    const previous = 'COR' + 'SARR_';
    const v = parseEnvExport([`${previous}SERVER_ADDRESS=:1`, `${previous}MEDIAKINDS_TV_MODE=active`, 'LOOTARR_SERVER_ADDRESS=:9000'].join('\n'));
    expect(v.server).toEqual({ 'server.address': ':9000' });
    expect(v.kinds).toEqual({});
  });

  it('skips lines it cannot place', () => {
    const v = parseEnvExport([
      '', '   ', 'LOOTARR_SERVER_PORT', 'OTHER_SERVER_ADDRESS=x', 'LOOTARR_MEDIAKINDS_MOVIE_ENABLED=true', 'LOOTARR_UNKNOWN_A_B=1',
      'LOOTARR_INDEXERS_KNABEN=1', 'LOOTARR_ROOTFOLDERS_1_PATH=/data/tv', 'LOOTARR_ROOTFOLDERS_1_FREE=9', 'LOOTARR_MCP_TOOLS_0=',
      'LOOTARR_MCP_OTHER=1', '  LOOTARR_DATA_DIR=/var/lib/lootarr  ', 'LOOTARR_LOG_LEVEL=debug', 'LOOTARR_AUTH_MODE=basic',
    ].join('\n'));
    expect(v.kinds).toEqual({});
    expect(v.instances).toEqual([]);
    expect(v.rootFolders).toEqual([{ path: '/data/tv', kind: '' }]);
    expect(v.mcp).toEqual({ enabled: false, scope: 'read', tools: [] });
    expect(v.server).toEqual({ 'data.dir': '/var/lib/lootarr', 'log.level': 'debug', 'auth.mode': 'basic' });
  });

  it('keeps instances of each section apart and groups their fields', () => {
    const v = parseEnvExport([
      'LOOTARR_SOURCES_A_TYPE=s', 'LOOTARR_MEDIASERVERS_A_TYPE=jellyfin', 'LOOTARR_MEDIASERVERS_A_LIBRARY_IDS_0=x',
      'LOOTARR_METADATA_TMDB_LANGUAGE=en', 'LOOTARR_CHATBOTS_TG_TYPE=telegram',
    ].join('\n'));
    expect(v.instances.map((i) => `${i.section}.${i.key}:${i.plugin}`)).toEqual(['sources.a:s', 'mediaServers.a:jellyfin', 'metadata.tmdb:', 'chatbots.tg:telegram']);
    expect(v.instances[1].values).toEqual({ library: { ids_0: 'x' } });
    expect(v.instances[2].values).toEqual({ language: 'en' });
  });
});

describe('storage events', () => {
  const ev = (type: string, data?: Record<string, unknown>) => ({ eventId: 'x', type, occurredAt: '', actor: 'system', data });
  it('name the folders and why lootarr waits', () => {
    const away = ev('storage.away', { folders: [{ path: '/movies', reason: 'is missing' }, { path: '/tv', reason: 'does not answer' }] });
    expect(eventSubject(away)).toBe('/movies, /tv');
    expect(eventDetail(away)).toBe('/movies is missing · /tv does not answer');
    expect(eventView(away)).toEqual({ label: 'Storage is away', family: 'health', value: 'failing' });
  });
  it('need no folders once all are back', () => {
    const back = ev('storage.back', {});
    expect(eventSubject(back)).toBe('All folders');
    expect(eventDetail(back)).toBeUndefined();
    expect(eventView(back).value).toBe('ok');
    expect(integrationName({ type: 'storage', key: 'folders' })).toBe('Library and download folders');
  });
});

describe('settingsFor', () => {
  it('opens general settings for folders, disks and config, plugins for the rest', () => {
    expect(settingsFor('rootFolder')).toBe('#/settings/general');
    expect(settingsFor('libraryFiles')).toBe('#/settings/general');
    expect(settingsFor('disk')).toBe('#/settings/general');
    expect(settingsFor('config')).toBe('#/settings/general');
    expect(settingsFor('recycle')).toBe('#/settings/general');
    expect(settingsFor('held')).toBe('#/settings/general');
    expect(settingsFor('storage')).toBe('#/settings/general');
    expect(settingsFor('indexer')).toBe('#/settings/plugins');
  });

  it('opens the system screens of peers, backups and logs, and never a built-in object key', () => {
    expect(settingsFor('peer')).toBe('#/system/federation');
    expect(settingsFor('backup')).toBe('#/system/backups');
    expect(settingsFor('log')).toBe('#/system/logs');
    expect(settingsFor('toString')).toBe('#/settings/plugins');
    expect(settingsFor('constructor')).toBe('#/settings/plugins');
  });

  it('opens the page of a download client, connection or metadata provider', () => {
    expect(settingsFor('downloader', 'harbourbox')).toBe('#/settings/download-clients/harbourbox');
    expect(settingsFor('notifier', 'my phone')).toBe('#/settings/connections/notifications.my%20phone');
    expect(settingsFor('mediaserver', 'plex')).toBe('#/settings/connections/mediaServers.plex');
    expect(settingsFor('chatbot', 'tg')).toBe('#/settings/connections/chatbots.tg');
    expect(settingsFor('metadata', 'tmdb')).toBe('#/settings/metadata/tmdb');
    expect(settingsFor('artwork', 'fanart')).toBe('#/settings/metadata/fanart');
    expect(settingsFor('downloader')).toBe('#/settings/download-clients');
    expect(settingsFor('notifier')).toBe('#/settings/connections');
    expect(settingsFor('metadata')).toBe('#/settings/metadata');
    expect(settingsFor('indexer', 'knaben')).toBe('#/settings/plugins');
  });
});

describe('plugin form', () => {
  it('maps manifest fields to schema fields and locks every value', () => {
    expect(toSchemaField({ key: 'token', type: 'secret', label: 'Token' })).toMatchObject({ type: 'text', secret: true });
    expect(toSchemaField({ key: 'mode', type: 'enum', label: 'Mode', options: ['a', 'b'], showIf: 'on=true' }))
      .toMatchObject({ type: 'select', options: [{ value: 'a', label: 'a' }, { value: 'b', label: 'b' }], visibleWhen: { field: 'on', equals: true } });
    const v = instanceView(
      { section: 'indexers', key: 'knaben', plugin: 'torznab', name: 'Knaben', values: { url: 'http://x', priority: '10' }, secrets: { apikey: 'LOOTARR_SECRET_INDEXERS_KNABEN_APIKEY' } },
      { id: 'torznab', kind: 'indexer', version: '1', apiVersion: 1, name: 'Torznab', delivery: 'builtin', settings: [
        { key: 'url', type: 'url', label: 'URL' }, { key: 'apiKey', type: 'secret', label: 'API key' }, { key: 'priority', type: 'number', label: 'Priority' },
      ] },
    );
    expect(v.values).toEqual({ name: 'Knaben', url: 'http://x', priority: 10 });
    expect(v.meta.apiKey).toEqual({ managed: 'indexers.knaben.apiKey', isSet: true, ref: '${env:LOOTARR_SECRET_INDEXERS_KNABEN_APIKEY}' });
    expect(v.meta.url).toEqual({ managed: 'indexers.knaben.url' });
  });
});

describe('applyList', () => {
  const rows = [movie({ id: 1, title: 'Alien', year: 1979 }), movie({ id: 2, title: 'Brazil', year: 1985, monitored: false }), movie({ id: 3, title: 'Arrival', year: 2016 })];
  const spec = { text: (m: Movie) => m.title, facets: { monitored: (m: Movie) => (m.monitored ? 'yes' : 'no') }, sortKeys: { title: (m: Movie) => m.title, year: (m: Movie) => m.year } };
  it('filters by text and facets and sorts both ways', () => {
    expect(applyList(rows, { q: 'a', facets: {} }, { column: 'title', direction: 'asc' }, spec).map((m) => m.id)).toEqual([1, 3, 2]);
    expect(applyList(rows, { q: '', facets: { monitored: ['yes'] } }, { column: 'year', direction: 'desc' }, spec).map((m) => m.id)).toEqual([3, 1]);
    expect(applyList(rows, { q: 'zzz', facets: {} }, undefined, spec)).toEqual([]);
  });
  it('counts facet values', () => {
    expect(facetCounts(rows, (m) => (m.monitored ? 'yes' : 'no'))).toEqual({ yes: 2, no: 1 });
  });
});

describe('health attention', () => {
  const h = (o: Partial<IntegrationHealth>): IntegrationHealth => ({ ref: { type: 'indexer', key: 'x' }, status: 'ok', since: '2026-11-22T11:00:00Z', consecutiveFailures: 0, ...o });
  const until = new Date(NOW + 25 * 60_000);
  const hhmm = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', hour12: false }).format(until);

  it('treats a rate limit being waited out as a wait, not a problem', () => {
    const wait = h({ status: 'backed_off', lastErrorClass: 'rate_limited', nextRetryAt: until.toISOString() });
    expect(isWaiting(wait, NOW)).toBe(true);
    expect(needsAttention(wait, NOW)).toBe(false);
    expect(waitingText(wait, NOW)).toBe(`Waiting until ${hhmm} (rate limit)`);
    expect(isWaiting(h({ status: 'backed_off' }), NOW)).toBe(true);
    expect(waitingText(h({ status: 'backed_off' }))).toBe('Waiting (rate limit)');
  });

  it('names the day of a wait that ends on another day', () => {
    const at = (d: Date) => h({ status: 'backed_off', nextRetryAt: d.toISOString() });
    const evening = new Date(2026, 10, 30, 22, 0).getTime();
    expect(waitingText(at(new Date(2026, 11, 1, 15, 6)), evening)).toBe('Waiting until tomorrow 15:06 (rate limit)');
    expect(waitingText(at(new Date(2026, 11, 3, 9, 30)), evening)).toBe('Waiting until 3 Dec 09:30 (rate limit)');
  });

  it('needs attention once the wait has passed', () => {
    const passed = h({ status: 'backed_off', nextRetryAt: new Date(NOW - 60_000).toISOString() });
    expect(isWaiting(passed, NOW)).toBe(false);
    expect(needsAttention(passed, NOW)).toBe(true);
    const dueNow = h({ status: 'backed_off', nextRetryAt: new Date(NOW).toISOString() });
    expect(isWaiting(dueNow, NOW)).toBe(false);
  });

  it('counts the other problems and nothing healthy', () => {
    for (const status of ['degraded', 'failing', 'action_needed'] as const) expect(needsAttention(h({ status }), NOW)).toBe(true);
    for (const status of ['ok', 'disabled'] as const) expect(needsAttention(h({ status }), NOW)).toBe(false);
    expect(isWaiting(h({ status: 'failing', nextRetryAt: until.toISOString() }), NOW)).toBe(false);
  });
});

describe('nothingAdded', () => {
  it('ends the cause as a sentence before saying nothing was added', () => {
    expect(nothingAdded('no music metadata source is configured')).toBe('No music metadata source is configured. Nothing was added.');
    expect(nothingAdded('Lookup failed.')).toBe('Lookup failed. Nothing was added.');
    expect(nothingAdded('  Are you sure?  ')).toBe('Are you sure? Nothing was added.');
    expect(nothingAdded('set metadata.<name>.type: musicbrainz')).toBe('Set metadata.<name>.type: musicbrainz. Nothing was added.');
    expect(nothingAdded('')).toBe('Nothing was added.');
  });
});

describe('peer integrations', () => {
  it('names the type and links its settings to System › Federation', () => {
    expect(integrationType('peer')).toBe('Peer');
    expect(settingsFor('peer')).toBe('#/system/federation');
  });
});

describe('integrationType', () => {
  it('names the library files of a root folder', () => {
    expect(integrationType('libraryFiles')).toBe('Library files');
    expect(integrationType('recycle')).toBe('Recycle area');
    expect(integrationType('held')).toBe('Held item');
    expect(integrationType('somethingNew')).toBe('somethingNew');
  });
  it('names the settings check of a download client, opened from the plugin settings', () => {
    expect(integrationType('downloaderSetup')).toBe('Download client settings');
    expect(settingsFor('downloaderSetup')).toBe('#/settings/plugins');
  });
});

describe('indexerTrouble', () => {
  it('counts each way an indexer ended without an answer, apart', () => {
    expect(indexerTrouble({ indexers: 7, failed: 1, queued: 4 })).toBe('7 indexers: 1 failed, 4 queued');
    expect(indexerTrouble({ indexers: 3, failed: 0, timedOut: 1, skipped: 2 })).toBe('3 indexers: 1 timed out, 2 skipped');
    expect(indexerTrouble({ indexers: 1, failed: 1 })).toBe('1 indexer: 1 failed');
    expect(indexerTrouble({ indexers: 4, failed: 0 })).toBe('');
  });
});

describe('noGrabAction', () => {
  const calls: string[] = [];
  const fixes = { interactive: () => calls.push('interactive'), indexers: () => calls.push('indexers') };
  const run = (a: ReturnType<typeof noGrabAction>) => { calls.length = 0; a.onaction?.(); return [a.actionLabel, calls.join()]; };
  it('releases that were all rejected: "See why" opens interactive search, also when indexers were queued', () => {
    expect(run(noGrabAction({ indexers: 42, failed: 0, queued: 30, releases: 5 }, fixes))).toEqual(['See why', 'interactive']);
    expect(run(noGrabAction({ indexers: 4, failed: 0, releases: 5 }, fixes))).toEqual(['See why', 'interactive']);
  });
  it('no releases because indexers did not answer: the quick fix is the indexer settings', () => {
    expect(run(noGrabAction({ indexers: 42, failed: 2, queued: 30, releases: 0 }, fixes))).toEqual(['Check indexers', 'indexers']);
  });
  it('no releases from healthy indexers: search by hand', () => {
    expect(run(noGrabAction({ indexers: 4, failed: 0, releases: 0 }, fixes))).toEqual(['Interactive search', 'interactive']);
  });
  it('a screen without interactive search still offers the indexer fix, and nothing else', () => {
    const only = { indexers: fixes.indexers };
    expect(run(noGrabAction({ indexers: 4, failed: 0, releases: 0 }, only))).toEqual([undefined, '']);
    expect(run(noGrabAction({ indexers: 42, failed: 0, queued: 30, releases: 5 }, only))).toEqual(['Check indexers', 'indexers']);
    expect(run(noGrabAction({ indexers: 4, failed: 0, releases: 5 }, only))).toEqual([undefined, '']);
    expect(noGrabAction({ indexers: 4, failed: 0, releases: 0 }, only)).toEqual({});
  });
});

describe('backups and the log file', () => {
  const ev = (type: string, data?: Record<string, unknown>) => ({ eventId: 'b', type, occurredAt: '', actor: 'automation', data });
  it('labels every backup event', () => {
    expect(eventView(ev('backup.completed'))).toEqual({ label: 'Backup written', family: 'check', value: 'pass' });
    expect(eventView(ev('backup.failed'))).toEqual({ label: 'Backup failed', family: 'check', value: 'fail' });
    expect(eventView(ev('backup.removed'))).toEqual({ label: 'Backup removed', family: 'download', value: 'removed' });
    expect(eventView(ev('backup.restored'))).toEqual({ label: 'Restored from a backup', family: 'check', value: 'pass' });
    expect(eventView(ev('backup.restore_failed'))).toEqual({ label: 'Restore failed', family: 'check', value: 'fail' });
  });
  it('names the archive and says what happened to it', () => {
    const done = ev('backup.completed', { file: 'lootarr-20261208T031500Z-scheduled.tar.gz', sizeBytes: 18_874_368, kind: 'scheduled', reason: 'scheduled' });
    expect(eventSubject(done)).toBe('lootarr-20261208T031500Z-scheduled.tar.gz');
    expect(eventDetail(done)).toBe('scheduled · 18.9 MB');
    expect(eventDetail(ev('backup.failed', { kind: 'manual', reason: 'manual', error: 'not enough free space' }))).toBe('manual · not enough free space');
    expect(eventDetail(ev('backup.removed', { file: 'x.tar.gz', kind: 'scheduled', reason: 'retention' }))).toBe('retention');
    const restored = ev('backup.restored', { archive: 'a.tar.gz', beforeArchive: 'b.tar.gz' });
    expect(eventSubject(restored)).toBe('a.tar.gz');
    expect(eventDetail(restored)).toBe('the data before it is kept in b.tar.gz');
    expect(eventDetail(ev('backup.restore_failed', { archive: 'a.tar.gz', error: 'the archive is damaged' }))).toBe('the archive is damaged');
    expect(eventDetail(ev('backup.removed', {}))).toBeUndefined();
    expect(eventSubject(ev('backup.removed', {}))).toBe('backup.removed');
  });
  it('names the backup and log file health entries and links their screens', () => {
    expect(integrationType('backup')).toBe('Backups');
    expect(integrationType('log')).toBe('Log file');
    expect(integrationName({ type: 'log', key: 'file' })).toBe('lootarr.log');
    expect(integrationName({ type: 'backup', key: 'schedule' })).toBe('schedule');
    expect(settingsFor('backup')).toBe('#/system/backups');
    expect(settingsFor('log')).toBe('#/system/logs');
  });
});
