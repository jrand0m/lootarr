// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import {
  actionQuery, automationParams, filtersOf, itemHref, linkedDownload, ruleTile, loadLeaves, leafProperty, liveConfirm, loadActions, loadRules, loadRun, loadRuns, runOf, tabOf, toEvidence,
  toRuleRow, type Rule, type RuleAction,
} from './automation';
import type { Client } from './api/client';

const now = Date.parse('2026-06-01T12:00:00Z');
const rule: Rule = {
  id: 'deadrelease', description: 'Gives up a torrent proven to have no seeders', defaultMode: 'dry-run', mode: 'live', cap: 5, reversible: false,
  subject: 'download', source: 'stored', stored: { mode: 'live', setAt: '2026-05-30T10:00:00Z', used: true },
  schedule: { job: 'queue.deadrelease', intervalSeconds: 3600, enabled: true, nextRun: '2026-06-01T12:30:00Z', running: false },
  runNow: { available: true }, lastRun: { id: 9, ruleId: 'deadrelease', mode: 'live', startedAt: '2026-06-01T11:30:00Z', counts: { acted: 1 }, status: 'finished' },
  acted24h: 4,
};
const action: RuleAction = {
  id: 3, runId: 9, ruleId: 'deadrelease', mode: 'live', candidate: '88', classification: 'acted', status: 'acted', ops: ['remove', 'blocklist'],
  evidence: { title: 'A.Release', trials: 5, scrapeSeeds: 0, item: 'movie:12', peers: ['a', 'b'], limits: { trials: 4, scrapeSeeds: 0, hours: 48 } },
  undoAvailable: true, undoUntil: '2026-07-01T11:30:00Z', reason: 'Did: remove, blocklist', links: { download: 88, item: 'movie:12' }, ruleKnown: true,
  createdAt: '2026-06-01T11:30:00Z', actedAt: '2026-06-01T11:30:00Z',
};

describe('automation model', () => {
  it('turns a rule into a table row', () => {
    expect(toRuleRow(rule)).toEqual({
      id: 'deadrelease', description: rule.description, mode: 'live', source: 'stored', managed: undefined, stored: { mode: 'live', used: true },
      cap: 5, reversible: false, trigger: undefined, nextRun: '2026-06-01T12:30:00Z', acted24h: 4, runNow: { available: true },
      lastRun: { id: 9, mode: 'live', status: 'finished', startedAt: '2026-06-01T11:30:00Z', counts: { acted: 1 } },
    });
    const paused = toRuleRow({ ...rule, schedule: { ...rule.schedule!, enabled: false }, lastRun: undefined, trigger: '' });
    expect(paused.nextRun).toBeUndefined();
    expect(paused.lastRun).toBeUndefined();
    expect(toRuleRow({ ...rule, stored: undefined }).stored).toBeUndefined();
    expect(toRuleRow({ ...rule, schedule: undefined, trigger: 'when an upgrade replaces a file' }).trigger).toBe('when an upgrade replaces a file');
  });

  it('keeps the tab and filters in the URL and drops unknown values', () => {
    const p = new URLSearchParams('tab=actions&rule=deadrelease&classification=acted&status=nope&since=24h');
    expect(tabOf(p)).toBe('actions');
    expect(tabOf(new URLSearchParams('tab=other'))).toBe('rules');
    expect(filtersOf(p)).toEqual({ rule: 'deadrelease', classification: 'acted', since: '24h' });
    expect(filtersOf(new URLSearchParams('classification=x&status=undone&since=yesterday'))).toEqual({ status: 'undone' });
    expect(filtersOf(new URLSearchParams('since=2026-05-01T00:00:00Z')).since).toBe('2026-05-01T00:00:00Z');
    expect(automationParams('actions', { rule: 'a', since: '24h' }).toString()).toBe('tab=actions&rule=a&since=24h');
    expect(automationParams('rules').toString()).toBe('');
  });

  it('sends a relative range as a time', () => {
    expect(actionQuery({ since: '24h', rule: 'a' }, now)).toEqual({ rule: 'a', classification: undefined, status: undefined, since: '2026-05-31T12:00:00.000Z' });
    expect(actionQuery({ since: '7d' }, now).since).toBe('2026-05-25T12:00:00.000Z');
    expect(actionQuery({ since: '2026-05-01T00:00:00Z' }, now).since).toBe('2026-05-01T00:00:00.000Z');
    expect(actionQuery({}, now).since).toBeUndefined();
  });

  it('loads through the API paths of the contract', async () => {
    const api = { get: vi.fn(async () => ({})), page: vi.fn(async () => ({ items: [] })) } as unknown as Client;
    await loadRules(api);
    await loadRun(api, 4);
    await loadRuns(api, 'deadrelease', '20');
    await loadActions(api, { rule: 'x' }, '7');
    expect((api.get as ReturnType<typeof vi.fn>).mock.calls.map((c) => c[0])).toEqual(['rules', 'rules/runs/4']);
    expect((api.page as ReturnType<typeof vi.fn>).mock.calls).toEqual([
      ['rules/runs', '20', 50, { rule: 'deadrelease' }], ['rules/actions', '7', 200, { rule: 'x' }, undefined],
    ]);
  });

  it('reads the run of an event', () => {
    expect(runOf({ eventId: 'e', type: 'rule.run_completed', occurredAt: '', actor: 'automation', data: { runId: 9 } })).toBe(9);
    expect(runOf({ eventId: 'e', type: 'rule.undone', occurredAt: '', actor: 'user', data: {} })).toBeUndefined();
    expect(runOf({ eventId: 'e', type: 'rule.undone', occurredAt: '', actor: 'user' } as Parameters<typeof runOf>[0])).toBeUndefined();
  });

  it('links items that have a page', () => {
    expect(itemHref('movie:12')).toBe('#/library/movies/12');
    expect(itemHref('series:3')).toBe('#/library/tv/3');
    expect(itemHref('artist:4')).toBe('#/library/music/4');
    expect(itemHref('album:5')).toBe('#/library/music/albums/5');
    expect(itemHref('episode:6')).toBeUndefined();
    expect(itemHref('movie:x')).toBeUndefined();
    expect(itemHref('movie')).toBeUndefined();
  });

  it('explains an action with its thresholds, facts, links and undo deadline', () => {
    const ev = toEvidence(action, rule);
    expect(ev.rule).toEqual({ id: 'deadrelease', name: rule.description, href: '#/activity/automation?rule=deadrelease' });
    expect(ev.verdict).toBe('Did: remove, blocklist');
    expect(ev.mode).toBe('live');
    expect(ev.classification).toBe('acted');
    expect(ev.thresholds).toEqual([
      { label: 'Trials', limit: '4', observed: '5', exceeded: true },
      { label: 'Scrape seeds', limit: '0', observed: '0', exceeded: true },
      { label: 'Hours', limit: '48', observed: '', exceeded: false },
    ]);
    expect(ev.facts).toEqual([{ label: 'Title', value: 'A.Release' }, { label: 'Item', value: 'movie:12' }, { label: 'Peers', value: '["a","b"]' }]);
    expect(ev.action).toEqual({ summary: 'remove, blocklist', verb: 'Acts', at: action.actedAt });
    expect(ev.links).toEqual([
      { label: 'Open the download', href: '#/activity/queue?download=88' }, { label: 'Open the item', href: '#/library/movies/12' },
      { label: 'Open the run', href: '#/activity/automation/runs/9' },
    ]);
    expect(ev.undoUntil).toBe('2026-07-01T11:30:00Z');
  });

  it('names a rule that is gone and offers no undo once it is not available', () => {
    const ev = toEvidence({ ...action, undoAvailable: false, ops: null, evidence: undefined, links: {} });
    expect(ev.rule).toEqual({ id: 'deadrelease', name: 'deadrelease (no longer available)', href: undefined });
    expect(ev.undoUntil).toBeUndefined();
    expect(ev.action).toBeUndefined();
    expect(ev.thresholds).toEqual([]);
    expect(ev.facts).toEqual([]);
    expect(ev.links).toEqual([{ label: 'Open the run', href: '#/activity/automation/runs/9' }]);
  });

  it('reads evidence without usable limits as plain facts', () => {
    const ev = toEvidence({ ...action, evidence: { title: 'A.Release', limits: 0 } }, rule);
    expect(ev.thresholds).toEqual([]);
    expect(ev.facts).toEqual([{ label: 'Title', value: 'A.Release' }]);
  });

  it('says what going live means', () => {
    expect(liveConfirm(rule.mode === 'live' ? { ...rule, mode: 'dry-run' } : rule)).toEqual({
      title: 'Switch gives up a torrent proven to have no seeders to live?',
      body: ['Gives up a torrent proven to have no seeders.', 'It acts on at most 5 per run.', 'Its actions cannot be undone.'],
      confirm: 'Switch to live', cancel: 'Keep dry run',
    });
    const c = liveConfirm({ description: 'Moves files', cap: 0, reversible: true, mode: 'off' });
    expect(c.body.slice(1)).toEqual(['It acts on every match.', 'Each action can be undone for 30 days.']);
    expect(c.cancel).toBe('Keep off');
    expect(liveConfirm({ description: 'Moves files', cap: 1, reversible: true, mode: 'off' }).body[1]).toBe('It acts on at most 1 per run.');
  });

  it('reads the download a link narrows the queue to', () => {
    expect(linkedDownload(new URLSearchParams('download=88'))).toBe(88);
    expect(linkedDownload(new URLSearchParams(''))).toBeUndefined();
    expect(linkedDownload(new URLSearchParams('download=abc'))).toBeUndefined();
    expect(linkedDownload(new URLSearchParams('download=0'))).toBeUndefined();
    expect(linkedDownload(new URLSearchParams('download=1'))).toBe(1);
  });

  it('counts the rule actions of the last day for the dashboard and links to them', () => {
    expect(ruleTile({ items: [rule], acted24h: 4 }, false)).toEqual({
      label: 'Rule actions, 24 h', value: 4, kind: 'count', href: '#/activity/automation?tab=actions&since=24h', linkLabel: 'Review', loading: false,
    });
    expect(ruleTile(undefined, true)).toMatchObject({ value: null, loading: true });
    expect(ruleTile(undefined, false)).toMatchObject({ value: null, loading: false });
  });

  it('reads the automation settings and shows each with its doc and lock', async () => {
    const get = vi.fn(async () => ({ items: [] }));
    await loadLeaves({ get } as unknown as Client);
    expect(get).toHaveBeenCalledWith('config/effective', { section: 'automation' }, undefined);
    const managed = { key: 'automation.rotation.mode', kind: 'env', name: 'LOOTARR_AUTOMATION_ROTATION_MODE' };
    expect(leafProperty({ key: 'automation.rotation.mode', value: 'live', doc: 'How the queue rotates.', managed })).toEqual({
      key: 'automation.rotation.mode', label: 'automation.rotation.mode', value: 'live', doc: 'How the queue rotates.', mono: true, custom: true, managed,
    });
    expect(leafProperty({ key: 'a.b', value: '', doc: '' })).toMatchObject({ managed: undefined, value: '' });
  });
});
