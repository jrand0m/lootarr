// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { changeHow, settingsSections, sourceName } from './sections';

describe('settings sections', () => {
  it('lists the shipped sections with the instance count on plugins', () => {
    const s = settingsSections(3);
    expect(s.map((x) => x.id)).toEqual(['general', 'plugins', 'indexers', 'profiles', 'custom-formats', 'automation']);
    expect(s.find((x) => x.id === 'plugins')?.count).toBe(3);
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
