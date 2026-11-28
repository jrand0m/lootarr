import { describe, expect, it } from 'vitest';
import { nasCompose, pinnedVersion, version } from './samples';

describe('pinnedVersion', () => {
  it('reads the tag of the pinned image', () => {
    expect(pinnedVersion('    image: ghcr.io/jrand0m/corsarr:v1.2.3\n')).toBe('1.2.3');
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
  it('are shown under the current name only', () => {
    expect(nasCompose).toContain(`image: ghcr.io/jrand0m/lootarr:v${version}`);
    expect(nasCompose).not.toMatch(/corsarr/i);
  });
});
