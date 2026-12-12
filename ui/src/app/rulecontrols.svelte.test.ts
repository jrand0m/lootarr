// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { ApiError, type Client } from './api/client';
import type { Rule } from './automation';
import { RuleControls } from './rulecontrols.svelte';

const rule = (o: Partial<Rule> = {}): Rule => ({
  id: 'deadrelease', description: 'Gives up a torrent proven to have no seeders', defaultMode: 'dry-run', mode: 'dry-run', cap: 5, reversible: false,
  subject: 'download', source: 'default', runNow: { available: true }, acted24h: 0, ...o,
});

function setup(o: { put?: () => Promise<unknown>; post?: () => Promise<unknown> } = {}) {
  const api = {
    get: vi.fn(async () => ({ items: [rule(), rule({ id: 'recyclepurge', description: 'Deletes recycled files older than 7 days' })], acted24h: 3 })),
    put: vi.fn(o.put ?? (async (path: string, body: { mode: string }) => rule({ mode: body.mode, source: 'stored' }))),
    del: vi.fn(async () => rule({ source: 'default' })),
    post: vi.fn(o.post ?? (async () => ({ job: 'queue.deadrelease' }))),
  };
  const toasts = { push: vi.fn() };
  const c = new RuleControls(api as unknown as Client, toasts);
  return { api, toasts, c };
}

describe('RuleControls', () => {
  it('loads the rules as rows', async () => {
    const { c } = setup();
    expect(c.list).toEqual([]);
    await c.rules.load();
    expect(c.list.map((r) => r.id)).toEqual(['deadrelease', 'recyclepurge']);
    expect(c.rows[0]).toMatchObject({ id: 'deadrelease', mode: 'dry-run', cap: 5 });
    expect(c.ruleOf('recyclepurge')?.description).toBe('Deletes recycled files older than 7 days');
  });

  it('asks before going live, and saves only on yes', async () => {
    const { api, toasts, c } = setup();
    await c.rules.load();
    c.change(c.rows[0], 'live');
    expect(c.confirming?.id).toBe('deadrelease');
    expect(c.confirmCopy?.title).toBe('Switch gives up a torrent proven to have no seeders to live?');
    c.cancel();
    expect(c.confirming).toBeUndefined();
    expect(api.put).not.toHaveBeenCalled();
    c.change(c.rows[0], 'live');
    await c.confirm();
    expect(api.put).toHaveBeenCalledWith('rules/deadrelease/mode', { mode: 'live' });
    expect(c.confirming).toBeUndefined();
    expect(c.list[0]).toMatchObject({ mode: 'live', source: 'stored' });
    expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'Gives up a torrent proven to have no seeders: Live', tone: 'ok' }));
    expect(c.busy).toEqual([]);
  });

  it('saves other modes at once and says when the server refuses', async () => {
    const msg = "The config sets this rule's mode at automation.rules.deadrelease.mode; change it there.";
    const { api, toasts, c } = setup({ put: async () => { throw new ApiError(409, { code: 'managed', message: msg }); } });
    await c.rules.load();
    const saving = c.change(c.rows[0], 'off');
    expect(c.busy).toEqual(['deadrelease']);
    await saving;
    expect(api.put).toHaveBeenCalledWith('rules/deadrelease/mode', { mode: 'off' });
    expect(toasts.push).toHaveBeenCalledWith({ message: 'The mode did not change', detail: msg, tone: 'error' });
    expect(c.list[0].mode).toBe('dry-run');
    expect(c.busy).toEqual([]);
  });

  it('goes back to the default', async () => {
    const { api, toasts, c } = setup();
    await c.rules.load();
    await c.reset(c.rows[0]);
    expect(api.del).toHaveBeenCalledWith('rules/deadrelease/mode');
    expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'Gives up a torrent proven to have no seeders: back to Dry run' }));
    api.del.mockResolvedValueOnce(rule({ mode: 'paused' as Rule['mode'] }));
    await c.reset(c.rows[0]);
    expect(toasts.push).toHaveBeenLastCalledWith(expect.objectContaining({ message: 'Gives up a torrent proven to have no seeders: back to paused' }));
  });

  it('runs a rule now, or says why not in the server words', async () => {
    const { api, toasts, c } = setup();
    await c.rules.load();
    await c.runNow(c.rows[0]);
    expect(api.post).toHaveBeenCalledWith('rules/deadrelease/run');
    expect(toasts.push).toHaveBeenCalledWith({ message: 'Running now', detail: 'Gives up a torrent proven to have no seeders', tone: 'info' });
    const off = setup({ post: async () => { throw new ApiError(409, { code: 'rule_off', message: 'This rule is off; set it to dry-run or live to run it.' }); } });
    await off.c.rules.load();
    await off.c.runNow(off.c.rows[0]);
    expect(off.toasts.push).toHaveBeenCalledWith({ message: 'The rule did not run', detail: 'This rule is off; set it to dry-run or live to run it.', tone: 'error' });
  });
});
