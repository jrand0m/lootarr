// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { adoptChoices, adoptSegments, candidateKey, matchLabel, planGroups, planOp, replaceLines } from './provider-panel';
import type { AdoptionCandidate, ProviderEntry } from '../../../api/types';

const entry = (action: ProviderEntry['action'], type: ProviderEntry['type'] = 'profile', extra: Partial<ProviderEntry> = {}): ProviderEntry =>
  ({ type, key: `k${action}`, localKey: action, name: `N ${action}`, action, usedBy: 0, ...extra });

describe('provider plan', () => {
  it('maps every action and leaves unchanged out', () => {
    expect(planOp(entry('create'))?.op).toBe('create');
    expect(planOp(entry('update', 'format', { changes: [{ path: 'sizes.0.max', before: 60, after: 67 }] }))?.fields).toEqual([{ path: 'sizes.0.max', before: '60', after: '67' }]);
    expect(planOp(entry('retire'))?.op).toBe('prune');
    expect(planOp(entry('retireKeep', 'profile', { usedBy: 12 }))?.reason).toContain('used by 12 items');
    expect(planOp(entry('detached'))?.op).toBe('skip');
    expect(planOp(entry('config'))?.reason).toContain('config file');
    expect(planOp(entry('unchanged'))).toBeUndefined();
    const g = planGroups({ planId: 'p', entries: [entry('create'), entry('create', 'format'), entry('unchanged')] });
    expect(g.map((x) => [x.type, x.ops.length])).toEqual([['Quality profiles', 1], ['Custom formats', 1]]);
    expect(planGroups(undefined)[0].ops).toEqual([]);
    expect(planOp(entry('update'))?.fields).toEqual([]);
    expect(planOp(entry('update', 'profile', { changes: [{ path: 'a', before: undefined, after: 'x' }] }))?.fields).toEqual([{ path: 'a', before: null, after: 'x' }]);
    expect(planOp(entry('retireKeep', 'profile', { usedBy: 1 }))?.reason).toContain('used by 1 item:');
    const g2 = planGroups({ planId: 'p', entries: [entry('create', 'profile', { name: 'P' }), entry('retire', 'format', { name: 'F' })] });
    expect(g2[0].ops.map((o) => o.name)).toEqual(['P']);
    expect(g2[1].ops.map((o) => o.name)).toEqual(['F']);
  });
});

describe('adoption', () => {
  const prof: AdoptionCandidate = { declaredKey: 'g1medium', name: 'Medium · PS5', targetKey: 'mediumps5', targetName: 'Medium ~3GB/h - PS5', type: 'profile', match: 'sameName', usedBy: 30 };
  const fmt: AdoptionCandidate = { declaredKey: 'g1nosound', name: "Won't play", targetKey: 'audiops5', targetName: 'Audio - PS5', type: 'format', match: 'sameContent', usedBy: 1 };
  it('sends only adopt and replace and words the replace', () => {
    const chosen = { [candidateKey(prof)]: 'replace' as const, [candidateKey(fmt)]: 'keep' as const };
    expect(adoptChoices([prof, fmt], chosen)).toEqual([{ declaredKey: 'g1medium', targetKey: 'mediumps5', action: 'replace' }]);
    expect(replaceLines([prof, fmt], chosen)).toEqual(['30 items move from Medium ~3GB/h - PS5 to Medium · PS5; Medium ~3GB/h - PS5 stays as it is.']);
    expect(adoptChoices([prof], {})).toEqual([]);
  });
  it('offers replace for profiles only', () => {
    expect(adoptSegments(prof).map((s) => s.value)).toEqual(['keep', 'adopt', 'replace']);
    expect(adoptSegments(fmt).map((s) => s.value)).toEqual(['keep', 'adopt']);
    expect(matchLabel(fmt)).toBe('Same content');
    expect(matchLabel(prof)).toBe('Same name');
  });
});
