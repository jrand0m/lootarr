// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { nasCompose, pinnedVersion, version } from './samples';

describe('pinnedVersion', () => {
  it('reads the tag of the pinned image', () => {
    expect(pinnedVersion('    image: ghcr.io/jrand0m/lootarr:v1.2.3\n')).toBe('1.2.3');
    expect(pinnedVersion('image: ghcr.io/jrand0m/lootarr:v0.7.0')).toBe('0.7.0');
  });
  it('refuses a sample without a pinned release', () => {
    expect(() => pinnedVersion('image: ghcr.io/jrand0m/lootarr:latest')).toThrow(/pinned/);
  });
});

describe('samples', () => {
  it('pin a release version', () => {
    expect(version).toMatch(/^\d+\.\d+\.\d+$/);
  });
  it('reference the lootarr image', () => {
    expect(nasCompose).toContain(`image: ghcr.io/jrand0m/lootarr:v${version}`);
  });
});
