// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { claimed, claims } from './claims';
import { fixtures, fixtureTypes, samplesNamed } from '../fixtures';
import { measure } from '../limits';

const stories = import.meta.glob<string>('./*.stories.svelte', { eager: true, query: '?raw', import: 'default' });
const messageStories = Object.entries(stories).filter(([, source]) => source.includes('claims.'));
const fileName = (path: string) => path.replace('./', '').replace('.stories.svelte', '');

describe('the Telegram messages section', () => {
  it('has one story file per claim, each showing exactly its own claim', () => {
    expect(messageStories.map(([path]) => fileName(path)).sort()).toEqual(Object.keys(claims).sort());
    for (const [path, source] of messageStories) {
      expect(source.match(/claims\.(\w+)/g)).toEqual([`claims.${fileName(path)}`]);
      expect(source).toContain("title: 'Telegram messages/");
    }
  });

  it('claims every type on disk exactly once', () => {
    const all = Object.values(claims).flat();
    expect(new Set(all).size).toBe(all.length);
    for (const type of fixtureTypes()) expect(all).toContain(type);
  });

  it('shows the golden messages of the claimed types and names the ones not written yet', () => {
    const { fixtures: pickers, missing } = claimed(['pick', 'confirm', 'not-yet']);
    expect(new Set(pickers.map((f) => f.type))).toEqual(new Set(['pick', 'confirm']));
    expect(missing).toEqual(['not-yet']);
  });

  it('holds every edge sample of the status list, in both families', () => {
    const edges = ['edge-long-title', 'empty', 'unreachable', 'edge-0', 'edge-100', 'edge-no-eta', 'edge-steps', 'many'];
    for (const edge of edges) expect(samplesNamed(`status--${edge}`).map((f) => f.family)).toEqual(['emoji', 'text']);
  });

  it('flags both samples built over a limit, and they measure over it', () => {
    for (const name of ['status--breach-buttons', 'status--breach-text']) {
      const samples = samplesNamed(name);
      expect(samples.length).toBe(2);
      for (const f of samples) {
        expect(f.breach).toBe(true);
        expect(measure(f.message, f.limits).breaches.length).toBeGreaterThan(0);
      }
    }
    expect(fixtures.filter((f) => f.breach).length).toBe(4);
  });
});
