// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Fixtures for the Settings sections of download clients, connections, metadata, import and
// naming, and configuration: rows from the config file and the web UI, the plugins of a build,
// connection tests, live client state, the config status and the naming view.
import type {
  ConfigStatus, DownloaderLifecycle, DownloaderView, IntegrationHealth, IntegrationRow, IntegrationTest, NamingView, PluginManifest,
} from '../../app/api/types';
import type { SectionActions } from '../../app/screens/settings/integration-actions';

export const FIXTURE_NOW = new Date('2026-12-08T15:00:00Z');
const since = '2026-12-08T09:00:00Z';

const health = (type: string, key: string, over: Partial<IntegrationHealth> = {}): IntegrationHealth => ({
  ref: { type, key }, status: 'ok', since, lastOkAt: '2026-12-08T14:58:00Z', consecutiveFailures: 0, ...over,
});

export const integrationManifests: PluginManifest[] = [
  { id: 'qbittorrent', kind: 'downloader', version: '1', apiVersion: 1, name: 'qBittorrent', delivery: 'builtin', settings: [
    { key: 'url', type: 'url', label: 'Address', required: true, help: 'Web UI address of qBittorrent, such as http://box:8080.' },
    { key: 'username', type: 'text', label: 'User name' },
    { key: 'password', type: 'secret', label: 'Password' },
    { key: 'categories', type: 'map', label: 'Categories', help: 'Category per media kind, such as tv: tv-lootarr.' },
  ] },
  { id: 'sabnzbd', kind: 'downloader', version: '1', apiVersion: 1, name: 'SABnzbd', delivery: 'builtin', settings: [
    { key: 'url', type: 'url', label: 'Address', required: true },
    { key: 'apiKey', type: 'secret', label: 'API key', required: true },
  ] },
  { id: 'native', kind: 'notifier', version: '1', apiVersion: 1, name: 'Notifications', delivery: 'builtin', settings: [
    { key: 'urls', type: 'list', label: 'Service URLs', secret: true, required: true, help: 'One service URL per entry.' },
  ] },
  { id: 'plex', kind: 'mediaserver', version: '1', apiVersion: 1, name: 'Plex', delivery: 'builtin', settings: [
    { key: 'url', type: 'url', label: 'Address', required: true },
    { key: 'token', type: 'secret', label: 'Token', required: true },
  ] },
  { id: 'telegram', kind: 'chatbot', version: '1', apiVersion: 1, name: 'Telegram', delivery: 'builtin', settings: [
    { key: 'token', type: 'secret', label: 'Bot token', required: true },
  ] },
  { id: 'tmdb', kind: 'metadata', version: '1', apiVersion: 1, name: 'TMDB', delivery: 'builtin', settings: [
    { key: 'apiKey', type: 'secret', label: 'API key', required: true },
    { key: 'language', type: 'text', label: 'Language', default: 'en' },
  ] },
  { id: 'musicbrainz', kind: 'metadata', version: '1', apiVersion: 1, name: 'MusicBrainz', delivery: 'builtin', settings: [
    { key: 'url', type: 'url', label: 'Address', default: 'https://musicbrainz.org/' },
  ] },
];

const harbourboxManaged = { key: 'downloadClients.harbourbox', kind: 'file', file: '/config/lootarr.yml' };

export const integrationRows: IntegrationRow[] = [
  { section: 'downloadClients', key: 'harbourbox', name: 'Harbour box', plugin: 'qbittorrent', pluginName: 'qBittorrent', kind: 'downloader',
    source: 'config', managedBy: harbourboxManaged, editable: false, enabled: true, running: true,
    settings: { url: 'http://harbourbox:8080', username: 'lootarr', categories: { tv: 'tv-lootarr', movie: 'movies-lootarr' } },
    secretsSet: ['password'], health: health('downloader', 'harbourbox') },
  { section: 'downloadClients', key: 'dockside', name: 'Dockside usenet', plugin: 'sabnzbd', pluginName: 'SABnzbd', kind: 'downloader',
    source: 'ui', editable: true, enabled: true, running: true, settings: { url: 'http://dockside:8085' }, secretsSet: ['apiKey'],
    health: health('downloader', 'dockside', { status: 'failing', lastErrorClass: 'unreachable', lastErrorMessage: 'dockside:8085 did not answer', consecutiveFailures: 4, fixHint: 'Check that SABnzbd runs and the address is right.' }) },
  { section: 'notifications', key: 'phone', name: 'Phone and chat', plugin: 'native', pluginName: 'Notifications', kind: 'notifier',
    source: 'ui', editable: true, enabled: true, running: true, settings: { on: ['grab', 'import', 'health'] }, secretsSet: ['urls'],
    health: health('notifier', 'phone') },
  { section: 'notifications', key: 'family', name: 'Family room', plugin: 'native', pluginName: 'Notifications', kind: 'notifier',
    source: 'config', managedBy: { key: 'notifications.family', kind: 'file', file: '/config/lootarr.yml' }, editable: false, enabled: true, running: true,
    settings: {}, secretsSet: ['urls'], health: health('notifier', 'family') },
  { section: 'mediaServers', key: 'plex', name: 'Living room Plex', plugin: 'plex', pluginName: 'Plex', kind: 'mediaserver',
    source: 'ui', editable: true, enabled: true, running: true, settings: { url: 'http://plex:32400' }, secretsSet: ['token'],
    health: health('mediaserver', 'plex') },
  { section: 'chatbots', key: 'tg', name: 'Telegram bot', plugin: 'telegram', pluginName: 'Telegram', kind: 'chatbot',
    source: 'config', managedBy: { key: 'chatbots.tg', kind: 'env' }, editable: false, enabled: true, running: true, settings: {}, secretsSet: ['token'],
    health: health('chatbot', 'tg') },
  { section: 'metadata', key: 'tmdb', name: 'TMDB', plugin: 'tmdb', pluginName: 'TMDB', kind: 'metadata',
    source: 'config', managedBy: { key: 'metadata.tmdb', kind: 'file', file: '/config/lootarr.yml' }, editable: false, enabled: true, running: true,
    settings: { language: 'en' }, secretsSet: ['apiKey'], health: health('metadata', 'tmdb') },
  { section: 'metadata', key: 'mb', name: 'MusicBrainz mirror', plugin: 'musicbrainz', pluginName: 'MusicBrainz', kind: 'metadata',
    source: 'ui', editable: true, enabled: true, running: true, settings: { url: 'http://mb.harbour:5000/' }, secretsSet: [],
    health: health('metadata', 'mb', { status: 'failing', lastErrorClass: 'server_error', lastErrorMessage: 'the mirror answered HTTP 503', consecutiveFailures: 2 }) },
];

export const rowsOf = (...sections: IntegrationRow['section'][]) => integrationRows.filter((r) => sections.includes(r.section));

export const integrationPassed: IntegrationTest = { ok: true, message: 'connected', elapsedMs: 84 };
export const integrationFailed: IntegrationTest = { ok: false, class: 'auth', message: 'the client refused the password', elapsedMs: 120 };

/** A torrent client's lifecycle as its downloader view reports it. */
export const downloaderLifecycle: DownloaderLifecycle = {
  supported: true, autoRemove: true, keepSeeding: ['lan', 'lootarr-share'], seedQueueLimit: 'client', effectiveSeedQueueLimit: 172_800,
  lastSync: '2026-12-08T14:38:00Z', archived: 688, backfilled: true,
};

export const downloaderViews: DownloaderView[] = [
  { key: 'harbourbox', name: 'Harbour box', type: 'qbittorrent', protocols: ['torrent'], capabilities: ['pause-all', 'speed-limits', 'stats'],
    health: integrationRows[0].health,
    stats: { downSpeed: 4_200_000, upSpeed: 800_000, freeSpace: 1_830_000_000_000, paused: false, altSpeed: false, limits: { downKiB: 0, upKiB: 2048 }, version: '5.0.1' },
    lifecycle: downloaderLifecycle },
  { key: 'dockside', name: 'Dockside usenet', type: 'sabnzbd', protocols: ['usenet'], capabilities: ['stats', 'pause-all'],
    health: integrationRows[1].health, statsError: 'dockside:8085 did not answer' },
];

export const configStatusFile: ConfigStatus = {
  source: { kind: 'file', path: '/config/lootarr.yml' }, warnings: [],
  lastApply: { at: '2026-12-08T14:40:00Z', outcome: 'applied', eventId: 'ev1',
    detail: { reason: 'file-changed', source: 'file', path: '/config/lootarr.yml', live: ['downloadClients', 'notifications'] } },
};
export const configStatusFailed: ConfigStatus = {
  ...configStatusFile,
  lastApply: { at: '2026-12-08T14:52:00Z', outcome: 'failed', eventId: 'ev2',
    detail: { reason: 'invalid', source: 'file', path: '/config/lootarr.yml', error: 'downloadClients.harbourbox.url: must be an http(s) address (line 14)' } },
};
export const configStatusIgnored: ConfigStatus = {
  ...configStatusFile, source: { kind: 'file', path: '/config/lootarr.yml', ignored: ['LOOTARR_SERVER_PORT', '--log.level=debug'] },
  warnings: ['downloadClients.harbourbox.password is in clear text; use ${env:NAME} or ${file:/path}'],
};
export const configStatusEnv: ConfigStatus = { source: { kind: 'env' }, warnings: [],
  lastApply: { at: '2026-12-08T09:00:00Z', outcome: 'applied', eventId: 'ev0', detail: { reason: 'start', source: 'env' } } };
export const configStatusArgs: ConfigStatus = { ...configStatusEnv, source: { kind: 'args' } };
export const configStatusDefaults: ConfigStatus = { source: { kind: 'defaults' }, warnings: [],
  lastApply: { at: '2026-12-08T09:00:00Z', outcome: 'applied', eventId: 'ev0', detail: { reason: 'start', source: 'defaults' } } };

export const exportYaml = `# lootarr configuration. Set these environment variables: LOOTARR_SECRET_DOWNLOADCLIENTS_DOCKSIDE_APIKEY
downloadClients:
  dockside:
    type: sabnzbd
    name: Dockside usenet
    url: http://dockside:8085
    apiKey: \${env:LOOTARR_SECRET_DOWNLOADCLIENTS_DOCKSIDE_APIKEY}
`;
export const exportEnv = `LOOTARR_DOWNLOADCLIENTS_DOCKSIDE_TYPE=sabnzbd
LOOTARR_DOWNLOADCLIENTS_DOCKSIDE_NAME=Dockside usenet
LOOTARR_DOWNLOADCLIENTS_DOCKSIDE_URL=http://dockside:8085
LOOTARR_DOWNLOADCLIENTS_DOCKSIDE_APIKEY=\${env:LOOTARR_SECRET_DOWNLOADCLIENTS_DOCKSIDE_APIKEY}
`;

export const namingView: NamingView = {
  kinds: [
    { kind: 'tv', rename: true, colon: 'dash', templates: [
      { field: 'seriesFolder', label: 'Series folder', doc: 'Folder of a series.', template: '{Series Title} ({Year})' },
      { field: 'seasonFolder', label: 'Season folder', doc: 'Folder of a season.', template: 'Season {season:00}' },
      { field: 'episodeFile', label: 'Episode file', doc: 'File of an episode.', template: '{Series Title} - S{season:00}E{episode:00} - {Episode Title}',
        managedBy: { key: 'naming.tv.episodeFile', kind: 'file', file: '/config/lootarr.yml' } },
    ], examples: [
      { sample: 'Long title', folder: 'The Long Haul (2024)', sub: 'Season 01', file: 'The Long Haul - S01E03 - Night Crossing.mkv' },
      { sample: 'Colon in the title', folder: 'Harbour - Lights (2021)', sub: 'Season 02', file: 'Harbour - Lights - S02E01 - Return.mkv' },
      { sample: 'Multi-part', folder: 'The Long Haul (2024)', sub: 'Season 01', file: 'The Long Haul - S01E01-E02 - Pilot.mkv' },
    ] },
    { kind: 'movie', rename: true, colon: 'dash', templates: [
      { field: 'movieFolder', label: 'Movie folder', doc: 'Folder of a movie.', template: '{Movie Title} ({Year})' },
      { field: 'movieFile', label: 'Movie file', doc: 'File of a movie.', template: '{Movie Title} ({Year}) {Quality Full}' },
    ], examples: [
      { sample: 'Long title', folder: 'Dockside Story (2019)', file: 'Dockside Story (2019) Bluray-1080p.mkv' },
      { sample: 'Colon in the title', folder: 'Tides - The Return (2022)', file: 'Tides - The Return (2022) WEBDL-2160p.mkv' },
      { sample: 'Multi-part', folder: 'Harbour Saga (2020)', file: 'Harbour Saga (2020) part1 Bluray-1080p.mkv' },
    ] },
  ],
  import: { placement: 'hardlink, else copy', samples: 'skipped', extras: ['.nfo', '.srt'], recycleDays: 7,
    recycleRules: { upgradereplace: 'live', itemdelete: 'live', recyclepurge: 'dry-run' },
    managedBy: { recyclepurge: { key: 'automation.rules.recyclepurge.mode', kind: 'file', file: '/config/lootarr.yml' } } },
};

/**
 * In-memory section actions for stories: saves go through, tests pass except for the keys
 * listed as failing, and a delete of a client that still has downloads is refused.
 */
export function storyActions(failing: string[] = ['dockside', 'mb'], busy: Record<string, number> = { harbourbox: 3 }): SectionActions {
  return {
    onsave: async (_section, input) => (input.plugin === 'sabnzbd' && !input.saveAnyway ? { test: integrationFailed } : undefined),
    ontest: async (_section, key) => (failing.includes(key) ? integrationFailed : integrationPassed),
    ondelete: async (_section, key) => (busy[key] ? { downloads: busy[key] } : undefined),
  };
}
