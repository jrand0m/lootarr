// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Fixtures for the plugin module components and pages: a download-client module with every
// field type, groups and actions; installed modules; a catalogue with every offer state; and a
// hostile schema whose texts try to become markup.
import type { CatalogueEntry, CatalogueView, ModuleInfo, ModuleManifest, PluginPolicy } from '../../app/api/types';
import type { ModuleSchema } from '../forms/plugin-types';

export const harbourSchema: ModuleSchema = {
  fields: [
    { key: 'url', type: 'string', label: 'Address', pattern: 'url-http', required: true, description: 'Where the Harbour web UI listens, with the port.', hint: 'For example http://10.0.0.20:8080' },
    { key: 'username', type: 'string', label: 'Username', maxLength: 64 },
    { key: 'apiKey', type: 'secret', label: 'API key', required: true, description: 'Settings › Remote access in Harbour 🔑' },
    { key: 'category', type: 'string', label: 'Category', pattern: 'identifier', default: 'lootarr' },
    { key: 'paused', type: 'bool', label: 'Add paused', default: false, description: 'Queue downloads without starting them.' },
    { key: 'slots', type: 'int', label: 'Parallel downloads', min: 1, max: 20, default: 4 },
    { key: 'ratio', type: 'number', label: 'Seed ratio', min: 0, max: 10, decimals: 2 },
    { key: 'priority', type: 'enum', label: 'Priority', default: 'normal', options: [{ value: 'low', label: 'Low 🐢' }, { value: 'normal', label: 'Normal' }, { value: 'high', label: 'High ⚡' }] },
    { key: 'timeout', type: 'duration', label: 'Request timeout', minDuration: '5s', maxDuration: '5m', default: '30s' },
    { key: 'trackers', type: 'list<string>', label: 'Extra trackers', maxItems: 10 },
    { key: 'ports', type: 'list<int>', label: 'Listen ports', maxItems: 3 },
    { key: 'paths', type: 'map<string,string>', label: 'Path mappings', maxEntries: 10, description: 'Harbour folder → lootarr folder 📁' },
  ],
  groups: [
    { title: 'Connection', description: 'How lootarr reaches Harbour.', fields: ['url', 'username', 'apiKey'] },
    { title: 'Downloads', fields: ['category', 'paused', 'slots', 'ratio', 'priority', 'timeout', 'trackers', 'ports', 'paths'] },
  ],
  actions: [{ id: 'test', label: 'Test connection' }, { id: 'discover', label: 'Find categories' }],
};

export const harbourManifest: ModuleManifest = {
  id: 'harbourdl', name: 'Harbour', version: '1.3.0', kind: 'downloader', abiVersion: 1,
  description: 'Sends downloads to a Harbour client and follows their progress.\nWorks with Harbour 2.0 and later ✅',
  author: 'Harbour contributors', license: 'MIT', homepage: 'https://harbour.example/lootarr',
  permissions: { http: { hosts: ['$setting:url'] }, secrets: ['apiKey'] },
  limits: { memoryMiB: 32, callTimeoutMs: 5000, concurrency: 2 },
  settings: harbourSchema,
};

export const policyOpen: PluginPolicy = { uiInstall: true, autoUpdate: 'patch', catalogueUrl: 'https://plugins.example/index.json', lockKey: 'plugins.uiInstall' };
export const policyLocked: PluginPolicy = { ...policyOpen, uiInstall: false };

export const harbourModule: ModuleInfo = {
  id: 'harbourdl', version: '1.3.0', previous: '1.2.0', sha256: '9f2c1a7e4b0d55c3e8a1f6d2b7c4e9a0f3d8b2c6e1a5f9d4b8c3e7a2f6d1b5c9', kind: 'downloader',
  status: 'active', instances: 2, ops: ['add', 'list', 'remove', 'test'], manifest: harbourManifest,
  usedBy: [{ section: 'downloadClients', key: 'upstairs', name: 'Upstairs box', enabled: true }], source: 'catalogue',
};

export const modules: ModuleInfo[] = [
  harbourModule,
  {
    id: 'quaydl', version: '0.4.1', sha256: '1b5c9f2c1a7e4b0d55c3e8a1f6d2b7c4e9a0f3d8b2c6e1a5f9d4b8c3e7a2f6d1', kind: 'downloader', status: 'failed',
    error: 'the module asked for 512 MiB; the limit is 64 MiB', instances: 0,
    manifest: { ...harbourManifest, id: 'quaydl', name: 'Quay', version: '0.4.1', description: 'Quay download client.', homepage: undefined,
      permissions: { http: { hosts: ['$setting:url', 'api.quay.example'] } }, settings: { fields: [{ key: 'url', type: 'string', label: 'Address', pattern: 'url-http' }] } },
    usedBy: [], source: 'file',
  },
  {
    id: 'pierdl', version: '2.0.0', sha256: 'e7a2f6d1b5c99f2c1a7e4b0d55c3e8a1f6d2b7c4e9a0f3d8b2c6e1a5f9d4b8c3', kind: 'downloader', status: 'uninstalled', instances: 0,
    manifest: { ...harbourManifest, id: 'pierdl', name: 'Pier', version: '2.0.0', description: 'Pier download client.' },
    usedBy: [{ section: 'downloadClients', key: 'pier', name: 'Pier', enabled: true }], source: 'catalogue',
  },
];

/** The env export the instance pages read values from. */
export const harbourEnvExport = [
  'LOOTARR_DOWNLOADCLIENTS_UPSTAIRS_TYPE=harbourdl',
  'LOOTARR_DOWNLOADCLIENTS_UPSTAIRS_NAME=Upstairs box',
  'LOOTARR_DOWNLOADCLIENTS_UPSTAIRS_URL=http://10.0.0.20:8080',
  'LOOTARR_DOWNLOADCLIENTS_UPSTAIRS_USERNAME=media',
  'LOOTARR_DOWNLOADCLIENTS_UPSTAIRS_APIKEY=',
  'LOOTARR_DOWNLOADCLIENTS_UPSTAIRS_SLOTS=6',
  'LOOTARR_DOWNLOADCLIENTS_UPSTAIRS_TIMEOUT=1m',
  'LOOTARR_DOWNLOADCLIENTS_UPSTAIRS_TRACKERS_0=udp://tracker.example:1337',
  'LOOTARR_DOWNLOADCLIENTS_UPSTAIRS_PATHS_DOWNLOADS=/data/downloads',
].join('\n');

const entry = (id: string, name: string, version: string, over: Partial<CatalogueEntry> = {}): CatalogueEntry => ({
  id, name, version, kind: 'downloader', abiVersion: 1, description: `${name} download client.`, author: `${name} contributors`, license: 'MIT',
  permissions: { http: { hosts: ['$setting:url'] } }, size: 412_000, sha256: 'ab'.repeat(32), url: `https://plugins.example/${id}-${version}.wasm`, ...over,
});

export const catalogue: CatalogueView = {
  source: { url: 'https://plugins.example/index.json', release: '2026.11.3', generated: '2026-11-27T08:00:00Z', fetchedAt: '2026-11-27T09:12:00Z', stale: false },
  policy: policyOpen,
  offers: [
    { state: 'available', entry: entry('dockdl', 'Dock', '1.0.2', { description: 'Dock download client with categories and tags ⚡', homepage: 'https://dock.example' }) },
    { state: 'update', installed: '1.2.0', entry: entry('harbourdl', 'Harbour', '1.3.0', { permissions: harbourManifest.permissions }), diff: { addedHosts: [], removedHosts: [], addedSecrets: [], removedSecrets: [] } },
    {
      state: 'update_needs_approval', installed: '0.4.1',
      entry: entry('quaydl', 'Quay', '0.5.0', { permissions: { http: { hosts: ['$setting:url', 'api.quay.example', 'metrics.quay.example'] }, secrets: ['token'] } }),
      diff: { addedHosts: ['metrics.quay.example'], removedHosts: [], addedSecrets: ['token'], removedSecrets: [] },
    },
    { state: 'installed', installed: '2.0.0', entry: entry('pierdl', 'Pier', '2.0.0') },
    { state: 'older', installed: '3.1.0', entry: entry('wharfdl', 'Wharf', '3.0.0') },
    { state: 'incompatible', reason: 'needs lootarr ≥ 1.5.0', entry: entry('jettydl', 'Jetty', '1.0.0', { minLootarr: '1.5.0' }) },
  ],
};

export const catalogueStale: CatalogueView = {
  ...catalogue,
  source: { ...catalogue.source, fetchedAt: '2026-11-25T09:12:00Z', stale: true, error: 'plugins.example did not answer within 10 s' },
};

export const catalogueFailed: CatalogueView = {
  source: { url: 'https://plugins.example/index.json', stale: false, error: 'the index signature does not match the pinned key' },
  policy: policyOpen,
  offers: [],
};

/** Texts that try to become markup, links, styles or scripts. */
export const hostileTexts = [
  '<img src=x onerror=alert(1)>',
  '<script>alert("x")</script>',
  '"><svg onload=alert(1)>',
  '<a href="javascript:alert(1)">click</a>',
  '<style>body{display:none}</style>',
  '{' + '@html "<b>x</b>"}',
  'javascript:alert(1)',
  'https://evil.example/steal',
  '\u202Eevil\u202C and \u200Bzero-width',
  '<iframe src="https://evil.example"></iframe>',
  '&lt;b&gt;entity&lt;/b&gt;',
  '[link](https://evil.example) **bold**',
];

export const hostileSchema: ModuleSchema = {
  fields: [
    { key: 'url', type: 'string', label: hostileTexts[0], description: hostileTexts[1], pattern: 'url-http' },
    { key: 'mode', type: 'enum', label: hostileTexts[2], options: [{ value: 'a', label: hostileTexts[3] }, { value: 'b', label: hostileTexts[4] }] },
    { key: 'note', type: 'string', label: hostileTexts[5], description: hostileTexts[6] },
  ],
  groups: [{ title: hostileTexts[9], description: hostileTexts[7], fields: ['note'] }],
  actions: [{ id: 'test', label: hostileTexts[10] }],
};

/** A schema with a type outside the closed set. */
export const unsupportedSchema = { fields: [{ key: 'body', type: 'html', label: '<b>Body</b>' }] } as ModuleSchema;

/** A place's screen step: the manual fields show only after "Enter it myself". */
export const screenStepSchema: ModuleSchema = {
  fields: [
    { key: 'g1Screen', type: 'enum', label: 'Which screen do you watch on?', default: 'tv1080',
      options: [{ value: 'tv1080', label: '1080p TV, no HDR' }, { value: 'tv4kHdr10', label: '4K TV with HDR10' }, { value: 'manual', label: 'Enter it myself' }] },
    { key: 'g1ScreenRes', type: 'enum', label: 'Highest resolution', default: '1080', visibleWhen: { field: 'g1Screen', equals: 'manual' },
      options: [{ value: '720', label: '720p' }, { value: '1080', label: '1080p' }, { value: '2160', label: '4K' }] },
    { key: 'g1ScreenHdr', type: 'list<enum>', label: 'HDR it shows', visibleWhen: { field: 'g1Screen', equals: 'manual' },
      options: [{ value: 'hdr10', label: 'HDR10' }, { value: 'dv', label: 'Dolby Vision' }, { value: 'hlg', label: 'HLG' }] },
  ],
};

// The sound step of a place: a preset, or channels and formats entered by hand.
export const soundStepSchema: ModuleSchema = {
  fields: [
    { key: 'g1Sound', type: 'enum', label: 'Sound', default: 'homePodPair',
      options: [{ value: 'unset', label: 'Not set' }, { value: 'tvSpeakers', label: 'TV speakers' }, { value: 'homePodPair', label: '2× HomePod, stereo pair' },
        { value: 'manual', label: 'Enter your sound system yourself' }] },
    { key: 'g1SoundChannels', type: 'enum', label: 'Channels', default: 'stereo', visibleWhen: { field: 'g1Sound', equals: 'manual' },
      options: [{ value: 'stereo', label: 'Stereo' }, { value: 'surround51', label: '5.1 surround' }, { value: 'surround71', label: '7.1 surround' }] },
    { key: 'g1SoundDecode', type: 'list<enum>', label: 'Formats it plays', visibleWhen: { field: 'g1Sound', equals: 'manual' },
      options: [{ value: 'ac3', label: 'Dolby Digital' }, { value: 'eac3', label: 'Dolby Digital Plus' }, { value: 'atmos', label: 'Dolby Atmos' }, { value: 'dts', label: 'DTS' }] },
    { key: 'g1Receiver', type: 'bool', label: 'Do you play sound through a soundbar or AV receiver?', default: false, visibleWhen: { field: 'g1Sound', equals: 'unset' } },
  ],
};

// The last step of a place: sizes, per-item limits and when to upgrade.
export const sizeStepSchema: ModuleSchema = {
  fields: [
    { key: 'g1MovieGB', type: 'number', label: 'Most GB per movie', description: '0 means no limit.', default: 0, min: 0, max: 50, step: 0.5, decimals: 1 },
    { key: 'g1EpisodeGB', type: 'number', label: 'Most GB per episode', description: 'A season pack counts per episode.', default: 0, min: 0, max: 15, step: 0.5, decimals: 1 },
    { key: 'g1Upgrades', type: 'enum', label: 'Upgrades', default: 'goodEnough',
      options: [{ value: 'goodEnough', label: 'Until good enough' }, { value: 'keepImproving', label: 'Keep improving' }, { value: 'never', label: 'Never' }] },
  ],
};
