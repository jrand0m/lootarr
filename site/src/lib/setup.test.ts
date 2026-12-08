// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { tag } from './samples';
import { morePlatforms, targets } from './setup';

const root = resolve(__dirname, '../../..');

/** Every text file under a sample path (or the file itself), joined. */
function sampleText(path: string): string {
  const full = join(root, path);
  if (statSync(full).isFile()) return readFileSync(full, 'utf8');
  return readdirSync(full, { recursive: true, withFileTypes: true })
    .filter((d) => d.isFile())
    .map((d) => readFileSync(join(d.parentPath, d.name), 'utf8'))
    .join('\n');
}

// Lines the site adds around a sample's own commands: fetching the release files the sample
// says to download, the expanded form of deploy/docker/run.sh, and image references (pinned tag).
const fetchLine = /^(curl -fsSLO |tar -xzf |git clone |docker volume create |docker run --detach|  --|  ghcr\.io\/)/;
const variants = targets.flatMap((t) => t.variants);

describe('setup targets', () => {
  it('cover every platform the site promises', () => {
    expect(targets.map((t) => t.id)).toEqual(['docker', 'podman', 'linux', 'windows', 'macos', 'nas']);
    expect(variants.map((v) => v.id)).toEqual(expect.arrayContaining(['deb', 'rpm', 'apk', 'binary', 'systemd', 'homebrew', 'launchd',
      'synology', 'truenas', 'qnap', 'ugreen', 'unraid']));
  });

  it('point at sample paths that exist', () => {
    for (const p of [...variants.map((v) => v.sample), ...morePlatforms.map((m) => m.sample)]) expect(existsSync(join(root, p)), p).toBe(true);
  });

  it('pin the release the samples pin', () => {
    const refs = JSON.stringify(targets).match(/(releases\/download\/|lootarr:)v[\d.]+/g) ?? [];
    expect(refs.length).toBeGreaterThan(5);
    for (const r of refs) expect(r.endsWith(tag)).toBe(true);
  });

  it.each(variants.map((v) => [v.id, v] as const))('%s: every command line comes from its sample', (_, v) => {
    const text = sampleText(v.sample) + sampleText('README.md');
    for (const step of v.steps) {
      if (!step.code || step.lang === 'yaml') continue;
      for (const line of step.code.split('\n')) {
        const cmd = line.replace(/\s+#.*$/, '').replace(/\\$/, '').trim();
        if (!cmd || fetchLine.test(line)) continue;
        expect(text, `${v.id}: ${cmd}`).toContain(cmd);
      }
    }
  });
});
