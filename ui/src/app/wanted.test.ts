// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { budgetEstimate, lastResultText, qualityNames, reasonOf, searchMany, searchPath, searchToast, wantedCopy, wantedPath } from './wanted';
import type { SearchSummary } from './api/types';

describe('wanted lists', () => {
  it('takes the reason from the screen', () => {
    for (const s of ['missing', 'missingTv', 'missingMusic', undefined]) expect(reasonOf(s)).toBe('missing');
    for (const s of ['cutoff', 'cutoffTv', 'cutoffMusic']) expect(reasonOf(s)).toBe('cutoff_unmet');
  });

  it('names each list, its empty state and its endpoint', () => {
    const cut = wantedCopy('cutoff_unmet', 'tv');
    expect(cut).toMatchObject({ title: 'Cutoff unmet', emptyTitle: 'Everything you have meets its cutoff.', endpoint: 'wanted/cutoff/episodes', noun: 'episode' });
    expect(cut.describe(1, false)).toBe('1 episode below its quality cutoff');
    expect(cut.describe(200, true)).toBe('200+ episodes below their quality cutoff');
    expect(wantedCopy('cutoff_unmet', 'movie').endpoint).toBe('wanted/cutoff');
    expect(wantedCopy('cutoff_unmet', 'music').endpoint).toBe('wanted/cutoff/albums');
    const miss = wantedCopy('missing', 'movie');
    expect(miss).toMatchObject({ title: 'Missing', emptyTitle: 'Everything wanted is in the library', endpoint: 'wanted/missing', noun: 'movie' });
    expect(miss.describe(3, false)).toBe('3 monitored movies with no file yet');
    expect(wantedCopy('missing', 'tv')).toMatchObject({ emptyTitle: 'No episodes are missing', endpoint: 'wanted/missing/episodes' });
    expect(wantedCopy('missing', 'music')).toMatchObject({ emptyTitle: 'No albums are missing', endpoint: 'wanted/missing/albums', noun: 'album' });
    expect(cut.emptyBody).toBe('Episodes appear here while their files are below the quality their profile works towards.');
    for (const r of ['missing', 'cutoff_unmet'] as const) for (const k of ['movie', 'tv', 'music'] as const) expect(wantedCopy(r, k).emptyBody).not.toBe('');
  });

  it('links each kind inside the same list', () => {
    expect(wantedPath('cutoff_unmet', 'movie')).toBe('/wanted/cutoff');
    expect(wantedPath('cutoff_unmet', 'tv')).toBe('/wanted/cutoff/tv');
    expect(wantedPath('missing', 'music')).toBe('/wanted/missing/music');
    expect(searchPath('movie', 7)).toBe('movies/7/search');
    expect(searchPath('tv', 8)).toBe('episodes/8/search');
    expect(searchPath('music', 9)).toBe('albums/9/search');
  });

  it('asks first only above one backlog run', () => {
    const backlog = { perRun: 30, intervalSeconds: 3600 };
    expect(budgetEstimate(30, backlog)).toEqual({ confirm: false, hours: 1 });
    expect(budgetEstimate(31, backlog)).toEqual({ confirm: true, hours: 2 });
    expect(budgetEstimate(0, backlog)).toEqual({ confirm: false, hours: 0 });
    expect(budgetEstimate(61, { perRun: 30, intervalSeconds: 1800 })).toEqual({ confirm: true, hours: 2 });
  });

  it('says what the last search found', () => {
    expect(lastResultText(undefined)).toBe('Never searched');
    expect(lastResultText({ misses: 0 })).toBe('Never searched');
    expect(lastResultText({ misses: 1, lastSearched: 'x', lastResult: { indexers: 3, failed: 0, releases: 12, accepted: 0 } })).toBe('12 found, 0 accepted');
    expect(lastResultText({ misses: 0, lastSearched: 'x', lastResult: { indexers: 3, failed: 0, releases: 2, accepted: 1, grabbed: 'Rel.1080p' } })).toBe('Grabbed Rel.1080p');
    expect(lastResultText({ misses: 0, lastSearched: 'x' })).toBe('Searched');
  });

  it('names qualities from the quality list of the kind', () => {
    const names = qualityNames({ conditionKinds: [], qualities: { movie: [{ id: 'webdl-1080p', name: 'WEBDL-1080p' }], music: [{ id: 'flac', name: 'FLAC' }] } }, 'tv');
    expect(names('webdl-1080p')).toBe('WEBDL-1080p');
    expect(names('bluray-2160p')).toBe('bluray-2160p');
    expect(qualityNames({ conditionKinds: [], qualities: { music: [{ id: 'flac', name: 'FLAC' }] } }, 'music')('flac')).toBe('FLAC');
    expect(qualityNames(undefined, 'movie')('flac')).toBe('flac');
  });

  it('runs at most four searches at a time and settles every one in id order', async () => {
    let running = 0;
    let peak = 0;
    const run = async (id: number) => {
      running++;
      peak = Math.max(peak, running);
      await new Promise((r) => setTimeout(r, 10 - id));
      running--;
      if (id === 3) throw new Error('indexer down');
      return id * 10;
    };
    const ids = [1, 2, 3, 4, 5, 6, 7, 8, 9];
    const res = await searchMany(ids, run);
    expect(peak).toBe(4);
    expect(res.map((r) => (r.status === 'fulfilled' ? r.value : 'x'))).toEqual([10, 20, 'x', 40, 50, 60, 70, 80, 90]);
    expect(await searchMany([], run)).toEqual([]);
    peak = 0;
    await searchMany([1, 2], run, 1);
    expect(peak).toBe(1);
  });

  it('sums a batch of searches up in one toast', () => {
    const ok = (s: Partial<SearchSummary>): PromiseSettledResult<SearchSummary> => ({ status: 'fulfilled', value: { indexers: 1, failed: 0, releases: 1, accepted: 0, ...s } as SearchSummary });
    const fail: PromiseSettledResult<SearchSummary> = { status: 'rejected', reason: new Error('x') };
    expect(searchToast('movie', [ok({ grabbed: 'A' })])).toEqual({ message: 'Searched 1 movie: 1 grabbed', detail: undefined, tone: 'ok', grabbed: 1 });
    expect(searchToast('episode', [ok({}), ok({ inQueue: 1 })])).toMatchObject({ message: 'Searched 2 episodes: 0 grabbed', tone: 'info',
      detail: 'The rest had no release good enough yet; lootarr keeps watching the feeds. 1 episode already in the queue, not searched.' });
    expect(searchToast('album', [ok({ grabbed: 'A' }), fail, fail])).toMatchObject({ tone: 'warn', detail: '2 searches failed; check System › Health.' });
    expect(searchToast('movie', [ok({ shadowed: 'A' })])).toMatchObject({ tone: 'info', grabbed: 0, detail: '1 would be grabbed outside shadow mode.' });
    expect(searchToast('movie', [ok({ grabbed: 'A' }), ok({ shadowed: 'B' })]).detail).toBe('1 would be grabbed outside shadow mode.');
    expect(searchToast('episode', [ok({ inQueue: 1 })]).detail).toBe('1 episode already in the queue, not searched.');
  });
});
