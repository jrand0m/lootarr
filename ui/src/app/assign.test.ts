// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { ApiError, type Client } from './api/client';
import {
  adopt, adoptOptions, untracked, assign, assignOptions, attentionCount, chunk, episodeSummary, kindBlocked, kindChoiceLabel, parsedLine, resultSummary, seasonsOf, toneOf,
  type AssignResult, type AssignUnit,
} from './assign';

const unit = (id: number, season: number, number: number): AssignUnit => ({ item: { kind: 'tv', id }, season, number, label: `S${season}E${number}`, proposed: false });
const res = (id: number, status: AssignResult['status'], message = 'm'): AssignResult => ({ id, status, links: [], message });

describe('assign API', () => {
  it('reads the options with the kind and a non-empty query', async () => {
    const get = vi.fn().mockResolvedValue({});
    await assignOptions({ get } as unknown as Client, 4, 'tv', '');
    expect(get).toHaveBeenLastCalledWith('queue/4/assign', { kind: 'tv', q: undefined }, undefined);
    await assignOptions({ get } as unknown as Client, 4, undefined, 'ex');
    expect(get).toHaveBeenLastCalledWith('queue/4/assign', { kind: undefined, q: 'ex' }, undefined);
  });

  it('assigns in requests of at most 100 and keeps the order', async () => {
    const post = vi.fn((_: string, body: { targets: { id: number }[] }) => Promise.resolve({ results: body.targets.map((t) => res(t.id, 'assigned')) }));
    const targets = Array.from({ length: 205 }, (_, i) => ({ id: i }));
    const out = await assign({ post } as unknown as Client, { kind: 'movie', targets, dryRun: true });
    expect(post).toHaveBeenCalledTimes(3);
    expect(post.mock.calls[2][1]).toEqual({ kind: 'movie', targets: targets.slice(200), dryRun: true });
    expect(out.map((r) => r.id)).toEqual(targets.map((t) => t.id));
  });

  it('lists untracked downloads and reads the options to adopt one', async () => {
    const get = vi.fn().mockResolvedValue({});
    await untracked({ get } as unknown as Client);
    expect(get).toHaveBeenLastCalledWith('queue/untracked', undefined, undefined);
    await adoptOptions({ get } as unknown as Client, 'qb it', 'AB/C', 'tv', '');
    expect(get).toHaveBeenLastCalledWith('downloaders/qb%20it/torrents/AB%2FC/adopt', { kind: 'tv', q: undefined }, undefined);
  });

  it('adopts, and turns "no single match" into a result that needs a choice', async () => {
    const post = vi.fn().mockResolvedValueOnce(res(9, 'assigned'))
      .mockRejectedValueOnce(new ApiError(422, { code: 'no_match', message: 'No library item matches the name; pick one' },
        { result: { id: 0, status: 'needs-confirmation', links: [], message: '', candidates: [] } }))
      .mockRejectedValueOnce(new ApiError(409, { code: 'tracked', message: 'tracked' }));
    const api = { post } as unknown as Client;
    expect((await adopt(api, 'qb', 'MOV', { kind: 'movie' })).status).toBe('assigned');
    expect(post).toHaveBeenLastCalledWith('downloaders/qb/torrents/MOV/adopt', { kind: 'movie' });
    expect(await adopt(api, 'qb', 'MOV', { kind: 'movie' })).toEqual({ id: 0, status: 'needs-confirmation', links: [], message: 'No library item matches the name; pick one', candidates: [] });
    await expect(adopt(api, 'qb', 'MOV', { kind: 'movie' })).rejects.toThrow('tracked');
  });

  it('chunks', () => {
    expect(chunk([1, 2, 3], 2)).toEqual([[1, 2], [3]]);
    expect(chunk([], 2)).toEqual([]);
  });
});

describe('assign helpers', () => {
  it('counts downloads needing attention', () => {
    expect(attentionCount([{}, { attention: { reason: 'unlinked', message: '', assignable: true } }])).toBe(1);
  });

  it('summarises picked episodes', () => {
    const units = [unit(1, 1, 1), unit(2, 2, 1), unit(3, 2, 2), unit(4, 3, 1)];
    expect(episodeSummary(units, new Set())).toBe('No episodes');
    expect(episodeSummary(units, new Set([3]))).toBe('S02E02');
    expect(episodeSummary(units, new Set([2, 3]))).toBe('S02 · 2 episodes');
    expect(episodeSummary(units, new Set([4, 1, 2]))).toBe('S01–S03 · 3 episodes');
  });

  it('groups units by season in order', () => {
    expect(seasonsOf([unit(4, 3, 1), unit(1, 1, 1), unit(2, 1, 2)]).map((s) => [s.season, s.units.length])).toEqual([[1, 2], [3, 1]]);
  });

  it('says what the release name says', () => {
    expect(parsedLine({ title: 'Show Name', seasons: [2] })).toBe('Show Name · S02');
    expect(parsedLine({ title: 'Show Name', seasons: [2], episodes: [3, 4] })).toBe('Show Name · S02E03, S02E04');
    expect(parsedLine({ title: 'Example', year: 2021 })).toBe('Example · 2021');
    expect(parsedLine({ title: '', artist: 'The Band', album: 'First Record', year: 2001 })).toBe('The Band – First Record · 2001');
    expect(parsedLine({ title: '', album: 'Only Album' })).toBe('Only Album');
    expect(parsedLine({ title: '' })).toBe('No title found');
  });

  it('summarises results for a toast', () => {
    expect(resultSummary([res(1, 'assigned', 'Filed')])).toEqual({ message: 'Assigned', detail: 'Filed', tone: 'ok' });
    expect(resultSummary([res(1, 'failed', 'No')])).toEqual({ message: 'Not assigned', detail: 'No', tone: 'error' });
    expect(resultSummary([res(1, 'needs-confirmation', 'Pick')])).toEqual({ message: 'Needs your choice', detail: 'Pick', tone: 'warn' });
    expect(resultSummary([res(1, 'assigned'), res(2, 'assigned')])).toEqual({ message: 'Assigned 2 of 2', detail: undefined, tone: 'ok' });
    expect(resultSummary([res(1, 'assigned'), res(2, 'needs-confirmation')])).toEqual({ message: 'Assigned 1 of 2', detail: '1 need your choice', tone: 'warn' });
    expect(resultSummary([res(1, 'needs-confirmation'), res(2, 'failed'), res(3, 'assigned')]))
      .toEqual({ message: 'Assigned 1 of 3', detail: '1 need your choice · 1 failed', tone: 'error' });
  });

  it('tones and labels', () => {
    expect([toneOf('assigned'), toneOf('planned'), toneOf('failed'), toneOf('needs-confirmation')]).toEqual(['ok', 'ok', 'error', 'warn']);
    expect(kindChoiceLabel({ kind: 'music', category: 'music', mode: 'shadow' })).toBe('Music (shadow)');
    expect(kindChoiceLabel({ kind: 'tv', category: 'tv', mode: 'active' })).toBe('TV');
    expect(kindBlocked({ kind: 'book', category: 'books', mode: 'active', unavailable: 'Books cannot be imported yet' })).toBe('Books cannot be imported yet');
    expect(kindBlocked({ kind: 'tv', category: 'tv', mode: 'disabled' })).toBe('TV is turned off');
    expect(kindBlocked({ kind: 'tv', category: 'tv', mode: 'shadow' })).toBeUndefined();
  });
});
