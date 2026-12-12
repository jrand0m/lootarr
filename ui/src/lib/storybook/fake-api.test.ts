// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { Client } from '../../app/api/client';
import { fail, fakeFetch, items, pending, routeKey } from './fake-api';

const client = (routes: Parameters<typeof fakeFetch>[0]) => new Client({ fetch: fakeFetch(routes) });

describe('the story API', () => {
  it('keys a request by method and path, without the base or the query', () => {
    expect(routeKey('GET', 'api/v1/queue?limit=200')).toBe('GET queue');
    expect(routeKey('post', '/api/v1/jobs/rss/run')).toBe('POST jobs/rss/run');
  });

  it('answers a path with its fixture, whatever the method, unless a method key is more specific', async () => {
    const api = client({ queue: items([{ id: 1 }]), 'POST jobs/rss': { ok: true }, jobs: items([]) });
    expect(await api.list('queue', { limit: 200 })).toEqual([{ id: 1 }]);
    expect(await api.post('jobs/rss')).toEqual({ ok: true });
    expect(await api.list('jobs')).toEqual([]);
  });

  it('computes an answer from the request when the fixture is a function', async () => {
    const api = client({ 'artists/lookup': (url: URL) => items([{ term: url.searchParams.get('term') }]) });
    expect(await api.list('artists/lookup', { term: 'tide' })).toEqual([{ term: 'tide' }]);
  });

  it('serves text fixtures as plain text', async () => {
    expect(await client({ 'config/export': 'A=1\n' }).text('config/export')).toBe('A=1\n');
  });

  it('answers an unknown path with 404, so a missing fixture shows as the screen error', async () => {
    await expect(client({}).get('nothing')).rejects.toMatchObject({ status: 404, code: 'not_found' });
  });

  it('fails a route marked as failing with its status and code', async () => {
    await expect(client({ health: fail(503, 'downloader.unreachable', 'qBittorrent is not answering') }).get('health'))
      .rejects.toMatchObject({ status: 503, code: 'downloader.unreachable', message: 'qBittorrent is not answering' });
  });

  it('keeps a pending route loading until the request is cancelled', async () => {
    const ctl = new AbortController();
    let settled = false;
    const call = client({ queue: pending }).get('queue', undefined, ctl.signal).finally(() => { settled = true; });
    await new Promise((r) => setTimeout(r, 20));
    expect(settled).toBe(false);
    ctl.abort();
    await expect(call).rejects.toMatchObject({ code: 'aborted' });
  });

  it('answers 204 when the fixture is undefined', async () => {
    expect(await client({ 'DELETE blocklist/4': undefined }).del('blocklist/4')).toBeUndefined();
  });
});
