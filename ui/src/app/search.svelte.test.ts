// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, type Client } from './api/client';
import type { Decided } from './api/types';
import {
  canSearch, dialogAnswer, fromOption, grabToast, kindOptions, mergeResult, queryParams, readQuery, ReleaseSearch, toOption, toSource,
  type FoundResult, type GrabAnswer, type SearchLine, type SearchQuery,
} from './search.svelte';

const found = (key: string, ix: string, seeders = 1, id = `${ix}:${key}`): FoundResult => ({
  key, indexer: { key: ix, name: ix.toUpperCase() },
  release: { id, title: `T ${key}`, protocol: 'torrent', size: 1, publishedAt: '2026-12-01T00:00:00Z', indexers: [{ key: ix, name: ix.toUpperCase() }], seeders, peers: 0 },
});
const summary = (s: Partial<Record<string, number | boolean>> = {}): SearchLine =>
  ({ summary: { done: true, indexers: 2, ok: 2, skipped: 0, failed: 0, timedOut: 0, releases: 1, truncated: false, ...s } } as SearchLine);
const q = (text: string, over: Partial<SearchQuery> = {}): SearchQuery => ({ q: text, kind: '', indexers: [], cats: [], ...over });

interface Fake { client: Client; paths: string[]; signals: AbortSignal[]; requests: [string, string, unknown][] }
function fake(lines: SearchLine[], o: { fail?: Error; hold?: Promise<void>; reply?: (m: string, p: string, b: unknown) => unknown } = {}): Fake {
  const f: Fake = { paths: [], signals: [], requests: [], client: undefined as unknown as Client };
  f.client = {
    async *stream<T>(path: string, signal?: AbortSignal) {
      f.paths.push(path);
      f.signals.push(signal!);
      for (const l of lines) yield l as T;
      if (o.hold) await o.hold;
      if (o.fail) throw o.fail;
    },
    async list<T>(path: string, query?: Record<string, unknown>) {
      f.requests.push(['GET', path, query]);
      return (o.reply?.('GET', path, query) ?? []) as T[];
    },
    async request<T>(method: string, path: string, opts: { body?: unknown } = {}) {
      f.requests.push([method, path, opts.body]);
      return o.reply?.(method, path, opts.body) as T;
    },
    async post<T>(path: string, body?: unknown) {
      f.requests.push(['POST', path, body]);
      return o.reply?.('POST', path, body) as T;
    },
  } as unknown as Client;
  return f;
}

beforeEach(() => history.replaceState(null, '', '#/search'));

describe('search query', () => {
  it('reads and writes q, kind, indexers and categories in the URL', () => {
    const query = readQuery(new URLSearchParams('q=Dockside&kind=movie&indexers=a,b&cats=2000,2040&x=1'));
    expect(query).toEqual({ q: 'Dockside', kind: 'movie', indexers: ['a', 'b'], cats: ['2000', '2040'] });
    expect(queryParams(query, new URLSearchParams('x=1')).toString()).toBe('x=1&q=Dockside&kind=movie&indexers=a%2Cb&cats=2000%2C2040');
    expect(queryParams(q('  '), new URLSearchParams('q=a&kind=tv')).toString()).toBe('');
    expect(readQuery(new URLSearchParams())).toEqual(q(''));
  });

  it('needs words to search', () => {
    expect(canSearch(q(''))).toBe(false);
    expect(canSearch(q('   '))).toBe(false);
    expect(canSearch(q(' a '))).toBe(true);
  });

  it('offers only the enabled kinds', () => {
    expect(kindOptions(['tv', 'movie']).map((o) => o.value)).toEqual(['movie', 'tv']);
    expect(kindOptions(['movie', 'tv', 'music', 'book']).map((o) => o.label)).toEqual(['Movies', 'TV', 'Music', 'Books']);
  });
});

describe('merging results', () => {
  it('appends new releases and adds indexers to one already listed, keeping its place and the most seeders', () => {
    let rows = mergeResult([], found('a', 'one', 5));
    rows = mergeResult(rows, found('b', 'one', 1));
    rows = mergeResult(rows, found('a', 'two', 9));
    rows = mergeResult(rows, found('a', 'two', 2));
    expect(rows.map((r) => r.key)).toEqual(['a', 'b']);
    expect(rows[0].indexers.map((x) => x.key)).toEqual(['one', 'two']);
    expect(rows[0].release.seeders).toBe(9);
    expect(rows[0].release.id).toBe('one:a');
  });
});

describe('indexer outcomes', () => {
  const o = { source: 'x', name: 'X', count: 0, ms: 0, final: true };
  it('says why an indexer was skipped and when it may be asked again', () => {
    expect(toSource({ ...o, state: 'skipped', reason: 'query_limit', until: '2026-12-08T14:05:00Z' }, 'movie')).toMatchObject({ state: 'skipped', reason: 'query limit used up', until: '2026-12-08T14:05:00Z', untilLabel: 'resets' });
    expect(toSource({ ...o, state: 'skipped', reason: 'rate_limit', until: '2026-12-08T14:05:00Z' }, '')).toMatchObject({ reason: 'waiting out a rate limit', untilLabel: undefined });
    expect(toSource({ ...o, state: 'skipped', reason: 'disabled' }, '').reason).toBe('switched off');
    expect(toSource({ ...o, state: 'skipped', reason: 'unavailable' }, '').reason).toBe('not running');
    expect(toSource({ ...o, state: 'skipped', reason: 'kind' }, 'tv').reason).toBe('serves no TV categories');
    expect(toSource({ ...o, state: 'skipped', reason: 'kind' }, '').reason).toBe('serves none of these categories');
  });

  it('keeps counts, times and failures', () => {
    expect(toSource({ ...o, state: 'ok', count: 3, ms: 120 }, '')).toEqual({ id: 'x', name: 'X', state: 'ok', count: 3, ms: 120, final: true, reason: undefined, until: undefined, untilLabel: undefined });
    expect(toSource({ ...o, state: 'failed', message: 'HTTP 503', errorClass: 'upstream' }, '')).toMatchObject({ state: 'failed', reason: 'HTTP 503', count: undefined });
    expect(toSource({ ...o, name: '', state: 'pending', final: false }, '')).toMatchObject({ name: 'x', state: 'pending', ms: undefined });
  });
});

describe('ReleaseSearch', () => {
  it('streams a search, keeps it in the URL and ends with results', async () => {
    const f = fake([
      { source: { source: 'one', name: 'One', state: 'pending', count: 0, ms: 0, final: false } },
      { source: { source: 'two', name: 'Two', state: 'pending', count: 0, ms: 0, final: false } },
      { record: found('a', 'one') },
      { source: { source: 'one', name: 'One', state: 'ok', count: 1, ms: 10, final: true } },
      { record: found('a', 'two') },
      { source: { source: 'two', name: 'Two', state: 'ok', count: 1, ms: 20, final: true } },
      summary(),
    ]);
    const s = new ReleaseSearch(f.client);
    expect(s.status).toBe('idle');
    await s.run(q('Dock side', { kind: 'movie', cats: ['2000'] }));
    expect(f.paths).toEqual(['search/releases?q=Dock+side&kind=movie&cats=2000']);
    expect(location.hash).toBe('#/search?q=Dock+side&kind=movie&cats=2000');
    expect(s.rows).toHaveLength(1);
    expect(s.sources.map((x) => [x.id, x.state, x.count])).toEqual([['one', 'ok', 1], ['two', 'ok', 1]]);
    expect(s.status).toBe('results');
    expect(s.streaming).toBe(false);
  });

  it('shows partial results when some indexers failed and an error when all did', async () => {
    const failed = { source: { source: 'two', name: 'Two', state: 'failed', message: 'HTTP 503', count: 0, ms: 5, final: true } } as SearchLine;
    const s = new ReleaseSearch(fake([{ record: found('a', 'one') }, failed, summary({ ok: 1, failed: 1 })]).client);
    await s.run(q('x'));
    expect(s.status).toBe('partial');
    expect(s.failures.map((x) => x.name)).toEqual(['Two']);
    const all = new ReleaseSearch(fake([failed, summary({ ok: 0, failed: 1, timedOut: 1, releases: 0 })]).client);
    await all.run(q('x'));
    expect(all.status).toBe('error');
  });

  it('is empty when the indexers found nothing and says when there are no indexers', async () => {
    const none = new ReleaseSearch(fake([summary({ releases: 0 })]).client);
    expect(none.started).toBe(false);
    await none.run(q('x'));
    expect(none.status).toBe('empty');
    expect(none.started).toBe(true);
    const skipped = new ReleaseSearch(fake([summary({ ok: 0, skipped: 1, releases: 0 })]).client);
    await skipped.run(q('x'));
    expect(skipped.status).toBe('empty');
    const noIx = new ReleaseSearch(fake([summary({ indexers: 0, ok: 0, releases: 0 })]).client);
    await noIx.run(q('x'));
    expect(noIx.status).toBe('noIndexers');
  });

  it('is loading until the first release and keeps a refused search as its error', async () => {
    let release!: () => void;
    const s = new ReleaseSearch(fake([], { hold: new Promise((r) => (release = r)) }).client);
    const run = s.run(q('x'));
    await Promise.resolve();
    expect(s.status).toBe('loading');
    release();
    await run;
    const bad = new ReleaseSearch(fake([], { fail: new ApiError(400, { code: 'invalid', message: 'q is empty', field: 'q' }) }).client);
    await bad.run(q('x'));
    expect(bad.status).toBe('error');
    expect(bad.error?.code).toBe('invalid');
  });

  it('does not search without words', async () => {
    const f = fake([summary()]);
    const s = new ReleaseSearch(f.client);
    await s.run(q(' '));
    expect(f.paths).toEqual([]);
    expect(s.status).toBe('idle');
  });

  it('stops the running search on a new one and on leave', async () => {
    const f = fake([], { hold: new Promise(() => {}) });
    const s = new ReleaseSearch(f.client);
    void s.run(q('a'));
    await Promise.resolve();
    void s.run(q('b'));
    await Promise.resolve();
    expect(f.signals[0].aborted).toBe(true);
    expect(f.signals[1].aborted).toBe(false);
    s.stop();
    expect(f.signals[1].aborted).toBe(true);
    expect(s.streaming).toBe(false);
  });
});

const decided: Decided = {
  release: { id: 'one:a', title: 'T a', protocol: 'torrent', size: 1, publishedAt: '2026-12-01T00:00:00Z', indexers: [{ key: 'one', name: 'One' }], seeders: 3, peers: 0 },
  decision: { releaseId: 'one:a', accepted: false, reasons: [{ ruleId: 'blocklist.release', category: 'permanent', message: 'blocklisted' }], quality: 'WEBDL-1080p', resolution: 1080, formatScore: 0, rankKey: '1', override: 'confirm' },
};
const answer: GrabAnswer = { decision: decided, grab: { method: 'POST', path: '/api/v1/grabs', body: { movieId: 42, releaseId: 'one:a' } }, mode: 'active' };

describe('grab from a search', () => {
  it('suggests library items for a release and turns them into picker options', async () => {
    const f = fake([], { reply: () => [{ kind: 'movie', id: 42, title: 'Dockside', year: 2026, matched: true }] });
    const s = new ReleaseSearch(f.client);
    const got = await s.suggest('Dockside.2026.1080p', 'dock', 'movie');
    expect(f.requests[0]).toEqual(['GET', 'search/items', { title: 'Dockside.2026.1080p', q: 'dock', kind: 'movie' }]);
    expect(got).toEqual([{ value: 'movie:42', label: 'Dockside', description: '2026 · named by the release', kind: 'movie' }]);
    expect(toOption({ kind: 'tv', id: 7, title: 'The Docks', subtitle: 'TV', matched: false })).toEqual({ value: 'tv:7', label: 'The Docks', description: 'TV', kind: 'tv' });
    expect(fromOption(got[0])).toEqual({ kind: 'movie', id: 42 });
  });

  it('decides, then grabs with the answer\'s call, confirming only after an override', async () => {
    const f = fake([], { reply: (m, p) => (p === 'search/decisions' ? answer : { grab: {} }) });
    const s = new ReleaseSearch(f.client);
    const got = await s.decide('one:a', { kind: 'movie', id: 42 });
    expect(f.requests[0]).toEqual(['POST', 'search/decisions', { releaseId: 'one:a', item: { kind: 'movie', id: 42 } }]);
    expect('answer' in got && got.answer).toEqual(answer);
    const panel = dialogAnswer(got);
    expect('decision' in panel && panel.decision.verdict).toBe('reject');
    const accepted = dialogAnswer({ answer: { ...answer, decision: { ...answer.decision, decision: { ...answer.decision.decision, accepted: true } } } });
    expect('decision' in accepted && [accepted.decision.verdict, accepted.decision.rank, accepted.decision.candidates]).toEqual(['accept', 1, 1]);
    expect(await s.grab(answer, false)).toEqual({ outcome: 'sent' });
    expect(f.requests[1]).toEqual(['POST', 'grabs', { movieId: 42, releaseId: 'one:a' }]);
    await s.grab(answer, true);
    expect(f.requests[2]).toEqual(['POST', 'grabs', { movieId: 42, releaseId: 'one:a', confirm: true }]);
  });

  it('reads why a decision or a grab did not go through', async () => {
    const err = (status: number, code: string, body: Record<string, unknown> = {}) => new ApiError(status, { code, message: code }, body);
    const failing = (e: ApiError) => new ReleaseSearch(fake([], { reply: () => { throw e; } }).client);
    expect(await failing(err(404, 'release_expired')).decide('x', { kind: 'movie', id: 1 })).toEqual({ error: 'release_expired', expired: true });
    expect(dialogAnswer({ error: 'gone', expired: true })).toEqual({ error: 'gone', expired: true });
    expect((await failing(err(409, 'confirm_required', { decision: { reasons: [{ message: 'blocklisted' }] } })).grab(answer, false))).toEqual({ outcome: 'confirm', message: 'confirm_required', reasons: ['blocklisted'] });
    expect((await failing(err(403, 'refused')).grab(answer, true)).outcome).toBe('refused');
    expect((await failing(err(409, 'shadowed')).grab(answer, false)).outcome).toBe('shadowed');
    expect((await failing(err(404, 'not_found')).grab(answer, false)).outcome).toBe('expired');
    expect((await failing(err(500, 'internal')).grab(answer, false))).toEqual({ outcome: 'failed', message: 'internal', reasons: [] });
  });

  it('tells the outcome in a toast; a sent grab offers the queue', () => {
    const go = vi.fn();
    const sent = grabToast({ outcome: 'sent' }, 'T a', go);
    expect(sent).toMatchObject({ message: 'Grab sent: T a', tone: 'ok', actionLabel: 'Open queue' });
    sent.onaction!();
    expect(go).toHaveBeenCalledWith('/activity/queue');
    const shadow = grabToast({ outcome: 'shadowed' }, 'T a', go);
    expect(shadow).toMatchObject({ message: 'Would grab T a (shadow mode)', tone: 'info', actionLabel: 'Open history' });
    shadow.onaction!();
    expect(go).toHaveBeenLastCalledWith('/activity/history');
    expect(grabToast({ outcome: 'refused', message: 'no', reasons: ['executable'] }, 'T a', go)).toMatchObject({ message: 'lootarr will not grab this release', detail: 'executable', tone: 'error' });
    expect(grabToast({ outcome: 'expired', message: 'x', reasons: [] }, 'T a', go)).toMatchObject({ detail: 'The search results expired. Run the search again.', tone: 'error' });
    expect(grabToast({ outcome: 'confirm', message: 'x', reasons: ['a'] }, 'T a', go)).toMatchObject({ message: 'The grab needs your confirmation', detail: 'a', tone: 'warn' });
    expect(grabToast({ outcome: 'confirm', message: 'x', reasons: [] }, 'T a', go)).toMatchObject({ detail: 'x' });
    expect(grabToast({ outcome: 'failed', message: 'boom', reasons: [] }, 'T a', go)).toMatchObject({ message: 'The grab was not sent', detail: 'boom', tone: 'error' });
  });
});
