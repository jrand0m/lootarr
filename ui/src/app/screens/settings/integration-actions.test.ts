// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { ApiError, type Client } from '../../api/client';
import { refusalOf, sectionActions } from './integration-actions';

function fakeApi(fail?: ApiError) {
  const calls: [string, string, unknown?][] = [];
  const answer = (method: string) => async (p: string, body?: unknown) => {
    calls.push([method, p, body]);
    if (fail) throw fail;
    return { ok: true, message: 'connected', elapsedMs: 1 };
  };
  return { calls, api: { post: answer('POST'), put: answer('PUT'), del: answer('DELETE') } as unknown as Client };
}

describe('sectionActions', () => {
  it('creates, changes, tests and deletes through the integration routes, reloading after changes', async () => {
    const { api, calls } = fakeApi();
    const after = vi.fn();
    const a = sectionActions(api, after);
    expect(await a.onsave('downloadClients', { key: 'qbit', plugin: 'qbittorrent' })).toBeUndefined();
    expect(await a.onsave('notifications', { name: 'Phone' }, 'my phone')).toBeUndefined();
    expect(await a.ontest('metadata', 'tmdb')).toMatchObject({ ok: true });
    expect(await a.ondelete('mediaServers', 'plex')).toBeUndefined();
    expect(calls).toEqual([
      ['POST', 'integrations/downloadClients', { key: 'qbit', plugin: 'qbittorrent' }],
      ['PUT', 'integrations/notifications/my%20phone', { name: 'Phone' }],
      ['POST', 'integrations/metadata/tmdb/test', undefined],
      ['DELETE', 'integrations/mediaServers/plex', undefined],
    ]);
    expect(after).toHaveBeenCalledTimes(3);
  });

  it('sends a real message to test a notification and words what came back', async () => {
    const calls: string[] = [];
    const answers = [{ title: 'Imported', body: 'x', sent: true }, { title: 'Imported', body: 'x', sent: false, error: 'unreachable' }];
    const api = { post: async (p: string) => { calls.push(p); return answers.shift(); } } as unknown as Client;
    const a = sectionActions(api, vi.fn());
    expect(await a.ontest('notifications', 'my phone')).toMatchObject({ ok: true, message: 'sent "Imported"' });
    expect(await a.ontest('notifications', 'phone')).toMatchObject({ ok: false, message: 'unreachable' });
    expect(calls).toEqual(['notifications/my%20phone/test', 'notifications/phone/test']);
  });

  it('times a notification test from the request to the answer', async () => {
    vi.useFakeTimers();
    try {
      const api = { post: async () => { vi.advanceTimersByTime(250); return { title: 'Imported', sent: true }; } } as unknown as Client;
      expect((await sectionActions(api, vi.fn()).ontest('notifications', 'phone')).elapsedMs).toBe(250);
    } finally {
      vi.useRealTimers();
    }
  });

  it('turns refusals into what the views show and does not reload', async () => {
    const after = vi.fn();
    const test = { ok: false, message: 'wrong password', elapsedMs: 2 };
    const failed = sectionActions(fakeApi(new ApiError(422, { code: 'test_failed', message: 'x' }, { test })).api, after);
    expect(await failed.onsave('downloadClients', {})).toEqual({ test });
    const invalid = sectionActions(fakeApi(new ApiError(422, { code: 'invalid', message: 'bad url' }, { fields: [{ field: 'url', message: 'bad url' }] })).api, after);
    expect(await invalid.onsave('downloadClients', {})).toEqual({ fields: { url: 'bad url.' }, message: 'bad url' });
    const busy = sectionActions(fakeApi(new ApiError(409, { code: 'in_use', message: 'busy' }, { downloads: 3 })).api, after);
    expect(await busy.ondelete('downloadClients', 'qbit')).toEqual({ downloads: 3 });
    const uncounted = sectionActions(fakeApi(new ApiError(409, { code: 'in_use', message: 'busy' })).api, after);
    expect(await uncounted.ondelete('downloadClients', 'qbit')).toEqual({ downloads: 0 });
    const managed = sectionActions(fakeApi(new ApiError(409, { code: 'managed', message: 'set in the config file' })).api, after);
    expect(await managed.ondelete('downloadClients', 'qbit')).toEqual({ message: 'set in the config file' });
    expect(after).not.toHaveBeenCalled();
  });

  it('throws server and network failures on', () => {
    expect(() => refusalOf(new ApiError(500, { code: 'internal', message: 'x' }))).toThrow();
    expect(() => refusalOf(new ApiError(0, { code: 'network', message: 'x' }))).toThrow();
    expect(() => refusalOf(new Error('boom'))).toThrow('boom');
    expect(refusalOf(new ApiError(409, { code: 'exists', message: 'taken' }))).toEqual({ message: 'taken' });
  });
});
