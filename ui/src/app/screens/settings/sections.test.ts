// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import type { IntegrationRow } from '../../api/types';
import { changeHow, settingsSections, sourceName, talliesOf, publicAddress } from './sections';

describe('settings sections', () => {
  it('lists the shipped sections with the instance count on plugins', () => {
    const s = settingsSections(3);
    expect(s.map((x) => x.id)).toEqual([
      'general', 'plugins', 'indexers', 'download-clients', 'import', 'connections', 'metadata', 'profiles', 'custom-formats', 'automation', 'configuration', 'metadata-books',
    ]);
    expect(s.find((x) => x.id === 'plugins')?.count).toBe(3);
    expect(s.find((x) => x.id === 'download-clients')?.count).toBeUndefined();
  });

  it('counts integration rows per section and flags the failing ones', () => {
    const row = (section: IntegrationRow['section'], problem?: string): IntegrationRow => ({
      section, key: 'k', name: 'k', plugin: 'p', pluginName: 'P', kind: 'x', source: 'ui', editable: true, enabled: true, running: true,
      settings: {}, secretsSet: [], problem,
    });
    const s = settingsSections(undefined, talliesOf([row('downloadClients', 'gone'), row('notifications'), row('chatbots'), row('metadata')]));
    const at = (id: string) => s.find((x) => x.id === id);
    expect(at('download-clients')).toMatchObject({ count: 1, attention: true });
    expect(at('connections')).toMatchObject({ count: 2, attention: false });
    expect(at('metadata')).toMatchObject({ count: 1, attention: false });
  });
});

describe('config source wording', () => {
  it('tells how to change config for each source', () => {
    expect(changeHow('file', '/config/lootarr.yml')).toBe('Edit /config/lootarr.yml; lootarr picks up the change on its own.');
    expect(changeHow('file')).toBe('Edit the config file; lootarr picks up the change on its own.');
    expect(changeHow('args')).toBe('Change the --section.key=value arguments lootarr starts with, then restart it.');
    expect(changeHow('env')).toBe('Change the LOOTARR_* environment variables, then restart lootarr.');
    expect(changeHow(undefined)).toBe('Write a config file (download the export below as a start), point --configFile at it, then restart lootarr.');
  });

  it('names each source', () => {
    expect(sourceName('file', '/config/lootarr.yml')).toBe('the file /config/lootarr.yml');
    expect(sourceName('file')).toBe('the config file');
    expect(sourceName('args')).toBe('command-line arguments');
    expect(sourceName('env')).toBe('environment variables');
    expect(sourceName('defaults')).toBe('built-in defaults');
    expect(sourceName(undefined)).toBe('built-in defaults');
  });
});

describe('public address', () => {
  it('shows the address, says when it is not set, and waits for the config', () => {
    expect(publicAddress({ 'server.publicurl': 'https://lootarr.example.invalid' })).toBe('https://lootarr.example.invalid');
    expect(publicAddress({ 'server.publicurl': '' })).toBe('Not set: chat messages carry no link (server.publicUrl)');
    expect(publicAddress({})).toContain('Not set');
    expect(publicAddress(undefined)).toBe('—');
  });
});
