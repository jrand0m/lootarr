// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import type { LiveEvent, QualityProfile } from './api/types';
import { defaultProfile, profileName, profilesFor, refreshProfilesOn } from './context.svelte';
import { LiveEvents } from './live.svelte';

const profile = (o: Partial<QualityProfile>): QualityProfile => ({ key: 'any', name: 'Any', cutoff: 'hd', upgrades: true, ...o });
const profiles = [
  profile({ key: 'any', name: 'Any' }),
  profile({ key: 'hd1080p', name: 'HD-1080p', kinds: ['movie', 'tv'], default: ['movie'] }),
  profile({ key: 'lossless', name: 'Lossless', kinds: ['music'] }),
  profile({ key: 'webdl', name: 'WEB-DL', kinds: ['tv'], isDefault: true }),
];

describe('quality profiles', () => {
  it('names a profile by key, falling back to the key', () => {
    expect(profileName(profiles, 'hd1080p')).toBe('HD-1080p');
    expect(profileName(profiles, 'gone')).toBe('gone');
    expect(profileName(undefined, 'hd1080p')).toBe('hd1080p');
  });

  it('lists the profiles a kind may use in order', () => {
    expect(profilesFor(profiles, 'movie').map((p) => p.key)).toEqual(['any', 'hd1080p']);
    expect(profilesFor(profiles, 'music').map((p) => p.key)).toEqual(['any', 'lossless']);
    expect(profilesFor(undefined, 'movie')).toEqual([]);
  });

  it("picks the kind's default, else the overall default, else the first", () => {
    expect(defaultProfile(profiles, 'movie')?.key).toBe('hd1080p');
    expect(defaultProfile(profiles, 'tv')?.key).toBe('webdl');
    expect(defaultProfile(profiles, 'music')?.key).toBe('any');
    expect(defaultProfile(undefined, 'movie')).toBeUndefined();
  });
});

describe('profile names stay current', () => {
  it('reloads the profiles when a profile changes, a migration or config lands, or the stream comes back', async () => {
    vi.useFakeTimers();
    try {
      const live = new LiveEvents('e', () => ({ addEventListener() {}, close() {}, onopen: null, onerror: null }) as never);
      let loads = 0;
      const quiet: (boolean | undefined)[] = [];
      const profiles = { load: async (q?: boolean) => { loads++; quiet.push(q); } };
      const off = refreshProfilesOn(live, profiles);
      for (const type of ['quality.changed', 'migration.run_completed', 'config.applied', 'plugin.changed']) {
        live.emit({ type } as LiveEvent);
        await vi.advanceTimersByTimeAsync(500);
      }
      expect(loads).toBe(4);
      expect(quiet.every((q) => q === true)).toBe(true); // names on screen stay while it reloads
      off();
      live.emit({ type: 'quality.changed' } as LiveEvent);
      await vi.advanceTimersByTimeAsync(500);
      expect(loads).toBe(4);
    } finally {
      vi.useRealTimers();
    }
  });
});
