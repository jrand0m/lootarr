// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import type { QueueOrder } from './api/types';
import { queueRows, stateGroup, stateText, type StateRow } from './queuesort';

// Input order is the API order; positions come from the client queue.
const rows: StateRow[] = [
  { id: 'r1', state: 'downloading' },
  { id: 'r2', state: 'stalled' },
  { id: 'r3', state: 'queued' },
  { id: 'r4', state: 'queued' },
  { id: 'r5', state: 'failed' },
  { id: 'r6', state: 'import-blocked', held: true },
  { id: 'r7', state: 'downloading', paused: true },
  { id: 'r8', state: 'completed' },
  { id: 'r9', state: 'importing' },
  { id: 'r10', state: 'queued', held: true },
  { id: 'r11', state: 'verifying' },
  { id: 'r12', state: 'downloading' },
];
const order = {
  clients: [{ downloader: 'qb', queue: true }],
  items: [
    { id: 'r2', position: 1 }, { id: 'r3', position: 2, downplayed: true }, { id: 'r1', position: 3 }, { id: 'r4', position: 4 },
    { id: 'r6', position: 5 }, { id: 'r7', position: 6 }, { id: 'r10', position: 7 }, { id: 'r12', position: 8 },
  ],
} as unknown as QueueOrder;
const ids = (direction: 'asc' | 'desc' | 'natural', column = 'state') =>
  queueRows(rows, order, () => 'qb', { column, direction }).map((r) => r.id);

describe('stateGroup', () => {
  it('puts every state in one activity group', () => {
    const group = (state: string, mark: Partial<StateRow> = {}) => stateGroup({ id: 'x', state, ...mark });
    expect(['downloading', 'stalled'].map((s) => group(s))).toEqual(['downloading', 'downloading']);
    expect(group('queued')).toBe('queued');
    expect(group('queued', { downplayed: true })).toBe('queued');
    expect(['failed', 'import-blocked'].map((s) => group(s))).toEqual(['errors', 'errors']);
    expect(['completed', 'import-pending', 'importing', 'imported', 'removed', 'verifying'].map((s) => group(s))).toEqual(Array(6).fill('other'));
  });

  it('sends paused and held downloads to other unless they failed', () => {
    expect(stateGroup({ id: 'x', state: 'downloading', paused: true })).toBe('other');
    expect(stateGroup({ id: 'x', state: 'queued', held: true })).toBe('other');
    expect(stateGroup({ id: 'x', state: 'failed', paused: true })).toBe('errors');
    expect(stateGroup({ id: 'x', state: 'import-blocked', held: true })).toBe('errors');
  });
});

describe('stateText', () => {
  it('reads like the State cell: the label, then the markers in their order', () => {
    expect(stateText({ id: 'x', state: 'import-blocked' })).toBe('Import blocked');
    expect(stateText({ id: 'x', state: 'queued', downplayed: true, held: true, paused: true })).toBe('Queued Paused Held Downplayed');
    expect(stateText({ id: 'x', state: 'verifying' })).toBe('verifying');
  });
});

describe('queueRows', () => {
  it('follows the client queue when sorted by position, either way', () => {
    expect(ids('asc', 'position')).toEqual(['r2', 'r3', 'r1', 'r4', 'r6', 'r7', 'r10', 'r12', 'r5', 'r8', 'r9', 'r11']);
    expect(ids('desc', 'position')).toEqual(['r12', 'r10', 'r7', 'r6', 'r4', 'r1', 'r3', 'r2', 'r5', 'r8', 'r9', 'r11']);
  });

  it('sorts by the State text, ties in queue order', () => {
    expect(ids('asc')).toEqual(['r8', 'r1', 'r12', 'r7', 'r5', 'r6', 'r9', 'r4', 'r3', 'r10', 'r2', 'r11']);
  });

  it('reverses the State text and keeps ties in queue order', () => {
    expect(ids('desc')).toEqual(['r11', 'r2', 'r10', 'r3', 'r4', 'r9', 'r6', 'r5', 'r7', 'r1', 'r12', 'r8']);
  });

  it('groups downloading, queued, errors, then the rest, each in queue order', () => {
    expect(ids('natural')).toEqual(['r2', 'r1', 'r12', 'r3', 'r4', 'r6', 'r5', 'r7', 'r10', 'r8', 'r9', 'r11']);
  });

  it('carries the position and downplay mark onto the rows', () => {
    const r3 = queueRows(rows, order, () => 'qb', { column: 'state', direction: 'asc' }).find((r) => r.id === 'r3');
    expect(r3).toMatchObject({ position: 2, downplayed: true });
  });
});
