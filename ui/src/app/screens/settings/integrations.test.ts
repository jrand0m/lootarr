// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import type { IntegrationRow, PluginManifest } from '../../api/types';
import {
  connectionRef, groupMatrix, groupsOf,
  categoryLines, freeText, versionText,
  addSchema, afterSave, anyway, editView, inUseText, pluginChoices, receives, receivesText, rowAttention, rowHref, rowStatus, sourceText, tally,
  toEdit, toInput,
} from './integrations';

const qbit: PluginManifest = {
  id: 'qbittorrent', kind: 'downloader', version: '1', apiVersion: 1, name: 'qBittorrent', delivery: 'builtin',
  settings: [{ key: 'url', type: 'url', label: 'Address', required: true }, { key: 'password', type: 'secret', label: 'Password' }],
};
const native: PluginManifest = {
  id: 'native', kind: 'notifier', version: '1', apiVersion: 1, name: 'Notifications', delivery: 'builtin',
  settings: [{ key: 'urls', type: 'list', label: 'Service URLs', secret: true, required: true }],
};

const row = (over: Partial<IntegrationRow> = {}): IntegrationRow => ({
  section: 'downloadClients', key: 'qbit', name: 'qBittorrent', plugin: 'qbittorrent', pluginName: 'qBittorrent', kind: 'downloader',
  source: 'ui', editable: true, enabled: true, running: true, settings: { url: 'http://box:8080' }, secretsSet: ['password'], ...over,
});

describe('pluginChoices', () => {
  it('offers the plugins of the section only, by name', () => {
    const sab = { ...qbit, id: 'sabnzbd', name: 'SABnzbd' };
    expect(pluginChoices([sab, native, qbit], 'downloadClients')).toEqual([
      { value: 'qbittorrent', label: 'qBittorrent' }, { value: 'sabnzbd', label: 'SABnzbd' },
    ]);
    expect(pluginChoices([sab, native, qbit], 'notifications').map((c) => c.value)).toEqual(['native']);
  });
});

describe('forms', () => {
  it('adds key, name and the plugin settings; notifications also get groups and templates', () => {
    expect(addSchema(qbit, 'downloadClients').fields.map((f) => f.key)).toEqual(['key', 'name', 'url', 'password']);
    expect(addSchema(native, 'notifications').fields.map((f) => f.key)).toEqual(['key', 'name', 'urls', 'on', 'template.title', 'template.body']);
  });

  it('turns form values into requests, nesting templates', () => {
    expect(toInput('native', { key: 'phone', name: '', urls: ['ntfy://h/t'], 'template.title': 'T', 'template.body': 'B' })).toEqual({
      key: 'phone', plugin: 'native', name: undefined, settings: { urls: ['ntfy://h/t'], template: { title: 'T', body: 'B' } },
    });
    expect(toEdit({ name: 'Box' })).toEqual({ name: 'Box' });
    expect(toEdit({ url: 'http://x' })).toEqual({ settings: { url: 'http://x' } });
    expect(toEdit({})).toEqual({});
  });

  it('edits a web UI row with its secrets marked as set', () => {
    const v = editView(row(), qbit);
    expect(v.values).toEqual({ name: 'qBittorrent', url: 'http://box:8080' });
    expect(v.meta).toEqual({ password: { isSet: true } });
  });

  it('locks every field of a config row to its config key and flattens templates', () => {
    const n = row({ section: 'notifications', key: 'phone', source: 'config', settings: { on: ['grab'], template: { title: 'T' } }, secretsSet: ['urls'] });
    const v = editView(n, native);
    expect(v.values).toMatchObject({ on: ['grab'], 'template.title': 'T' });
    expect(v.meta.urls).toEqual({ managed: 'notifications.phone.urls', isSet: true });
    expect(v.meta['template.body']).toEqual({ managed: 'notifications.phone.template.body' });
  });
});

describe('rows', () => {
  it('shows a broken entry as failing, a switched-off one as disabled, else its health', () => {
    expect(rowStatus(row({ problem: 'plugin gone' }))).toBe('failing');
    expect(rowStatus(row({ enabled: false }))).toBe('disabled');
    expect(rowStatus(row({ health: { ref: { type: 'downloader', key: 'qbit' }, status: 'ok', since: '', consecutiveFailures: 0 } }))).toBe('ok');
    expect(rowStatus(row())).toBeUndefined();
  });

  it('needs attention when broken or failing while enabled', () => {
    const failing = { ref: { type: 'downloader', key: 'qbit' }, status: 'failing' as const, since: '', consecutiveFailures: 2 };
    expect(rowAttention(row({ health: failing }))).toBe(true);
    expect(rowAttention(row({ health: { ...failing, status: 'action_needed' } }))).toBe(true);
    expect(rowAttention(row({ health: failing, enabled: false }))).toBe(false);
    expect(rowAttention(row({ problem: 'x', enabled: false }))).toBe(true);
    expect(rowAttention(row())).toBe(false);
  });

  it('tallies the rows of some sections for the sidebar', () => {
    const rows = [row(), row({ key: 'b', problem: 'x' }), row({ section: 'notifications', key: 'n' })];
    expect(tally(rows, ['downloadClients'])).toEqual({ count: 2, attention: true });
    expect(tally(rows, ['notifications', 'mediaServers'])).toEqual({ count: 1, attention: false });
  });

  it('names the source and links each row to its page', () => {
    expect(sourceText(row())).toBe('Web UI');
    expect(sourceText(row({ source: 'config' }))).toBe('Config');
    expect(rowHref(row())).toBe('#/settings/download-clients/qbit');
    expect(rowHref({ section: 'metadata', key: 'tmdb' })).toBe('#/settings/metadata/tmdb');
    expect(rowHref({ section: 'mediaServers', key: 'plex' })).toBe('#/settings/connections/mediaServers.plex');
  });

  it('lists what a notifier receives, the defaults when it names none', () => {
    const n = row({ section: 'notifications', settings: {} });
    expect(receives(n)).toEqual(['grab', 'import', 'upgrade', 'downloadFailed', 'importFailed', 'manualAction']);
    expect(receivesText(row({ settings: { on: ['health', 'odd'] } }))).toBe('Health, odd');
  });
});

describe('save anyway', () => {
  const test = { ok: false, message: 'wrong password', elapsedMs: 3 };
  it('asks to confirm a failed test, then keeps the change on the second try', () => {
    const input = { key: 'qbit', plugin: 'qbittorrent' };
    expect(afterSave(input, undefined)).toEqual({ step: 'done' });
    expect(afterSave(input, { test })).toEqual({ step: 'confirm', input, test });
    expect(anyway(input)).toEqual({ ...input, saveAnyway: true });
    expect(afterSave(anyway(input), { test })).toEqual({ step: 'form', test });
    expect(afterSave(input, { fields: { url: 'bad' } })).toEqual({ step: 'form', test: undefined });
  });

  it('explains a delete refused while downloads run', () => {
    expect(inUseText(1)).toBe('One download still uses this client. Disable it instead, or wait until they finish.');
    expect(inUseText(3)).toBe('3 downloads still use this client. Disable it instead, or wait until they finish.');
  });
});

describe('client facts', () => {
  const view = { key: 'qbit', name: 'q', type: 'qbittorrent', protocols: [], capabilities: [] };
  it('shows the version and free space, or a dash while unreachable', () => {
    const stats = { downSpeed: 0, upSpeed: 0, freeSpace: 2_100_000_000, paused: false, altSpeed: false, limits: { downKiB: 0, upKiB: 0 }, version: '5.0.1' };
    expect(versionText({ ...view, stats })).toBe('5.0.1');
    expect(freeText({ ...view, stats })).toBe('2.1 GB');
    expect(versionText({ ...view, stats: { ...stats, version: undefined } })).toBe('—');
    expect(freeText({ ...view, stats: { ...stats, freeSpace: -1 } })).toBe('—');
    expect(versionText(undefined)).toBe('—');
    expect(freeText({ ...view, statsError: 'down' })).toBe('—');
    expect(freeText(undefined)).toBe('—');
    expect(freeText({ ...view, stats: { ...stats, freeSpace: 0 } })).toBe('0 B');
  });

  it('lists the categories of enabled kinds only', () => {
    const r = row({ settings: { categories: { tv: 'tv-lootarr', movie: 'films', music: 'tunes' } } });
    expect(categoryLines(r, ['tv', 'movie', 'book'])).toEqual(['TV: tv-lootarr', 'Movies: films']);
    expect(categoryLines(row({ settings: {} }), ['tv'])).toEqual([]);
  });
});

describe('notifier events', () => {
  it('shows the received groups as a matrix and reads the matrix back in order', () => {
    const m = groupMatrix(row({ section: 'notifications', settings: { on: ['health', 'grab'] } }));
    expect(m.grab).toEqual({ send: true });
    expect(m.import).toEqual({ send: false });
    expect(groupsOf({ ...m, import: { send: true } })).toEqual(['grab', 'import', 'health']);
    expect(groupsOf(groupMatrix(row({ settings: {} })))).toEqual(['grab', 'import', 'upgrade', 'downloadFailed', 'importFailed', 'manualAction']);
    expect(groupsOf({ grab: { send: true } })).toEqual(['grab']);
  });

  it('reads a connection page id', () => {
    expect(connectionRef('notifications.my.phone')).toEqual({ section: 'notifications', key: 'my.phone' });
    expect(connectionRef('mediaServers.plex')).toEqual({ section: 'mediaServers', key: 'plex' });
    expect(connectionRef('downloadClients.qbit')).toBeUndefined();
    expect(connectionRef('plex')).toBeUndefined();
    expect(connectionRef('.plex')).toBeUndefined();
    expect(connectionRef('notifications.')).toBeUndefined();
    expect(connectionRef('notificationsXphone')).toBeUndefined();
  });
});

describe('form fields', () => {
  it('shows the key and the templates in a fixed-width face and requires the key', () => {
    const fields = addSchema(native, 'notifications').fields;
    const field = (key: string) => fields.find((f) => f.key === key);
    expect(field('key')).toMatchObject({ required: true, mono: true });
    expect(field('template.title')).toMatchObject({ mono: true });
    expect(field('template.body')).toMatchObject({ mono: true });
  });
});
