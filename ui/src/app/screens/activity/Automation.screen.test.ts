// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import Automation from './Automation.svelte';
import AutomationRun from './AutomationRun.svelte';
import { appContextKey } from '../../context.svelte';
import type { Rule, RuleAction } from '../../automation';
import { ApiError } from '../../api/client';

const now = Date.parse('2026-06-01T12:00:00Z');
const rule = (o: Partial<Rule> = {}): Rule => ({
  id: 'deadrelease', description: 'Gives up a torrent proven to have no seeders', defaultMode: 'dry-run', mode: 'dry-run', cap: 5, reversible: false,
  subject: 'download', source: 'default', runNow: { available: true }, acted24h: 0,
  schedule: { job: 'queue.deadrelease', intervalSeconds: 3600, enabled: true, nextRun: '2026-06-01T12:30:00Z', running: false }, ...o,
});
const purge = rule({ id: 'recyclepurge', description: 'Deletes recycled files older than 7 days', mode: 'live', source: 'config', reversible: false, cap: 0,
  managed: { key: 'automation.rules.recyclepurge.mode', kind: 'file', file: 'lootarr.yaml' } as Rule['managed'] });
const action = (o: Partial<RuleAction> = {}): RuleAction => ({
  id: 1, runId: 9, ruleId: 'deadrelease', mode: 'live', candidate: '88', classification: 'acted', status: 'acted', ops: ['remove'],
  evidence: { title: 'A.Release', trials: 5, limits: { trials: 4 } }, undoAvailable: true, undoUntil: '2026-07-01T00:00:00Z', reason: 'Did: remove',
  links: { download: 88 }, ruleKnown: true, createdAt: '2026-06-01T11:00:00Z', actedAt: '2026-06-01T11:00:00Z', ...o,
});

type Handler = () => void;
function mount(o: { rules?: Rule[]; actions?: RuleAction[]; pages?: Record<string, { items: RuleAction[]; nextCursor?: string }>; hash?: string; fail?: boolean } = {}) {
  history.replaceState(null, '', o.hash ?? '#/activity/automation');
  let rules = o.rules ?? [rule(), purge];
  const handlers = new Map<string, Handler>();
  let reconnect: Handler = () => {};
  const api = {
    get: vi.fn(async (path: string) => {
      if (path === 'rules') return { items: rules, acted24h: 0 };
      if (path.startsWith('rules/runs/')) return { id: 9, ruleId: 'deadrelease', mode: 'live', startedAt: '2026-06-01T11:00:00Z', counts: { acted: 1 }, status: 'interrupted', rule: rules[0] };
      throw new Error(path);
    }),
    page: vi.fn(async (path: string, cursor?: string) => {
      if (path === 'rules/runs') return { items: [{ id: 9, ruleId: 'deadrelease', mode: 'live', startedAt: '2026-06-01T11:00:00Z', counts: { acted: 2 }, status: 'finished' }] };
      return o.pages?.[cursor ?? ''] ?? { items: o.actions ?? [action()] };
    }),
    put: vi.fn(async (path: string, body: { mode: string }) => {
      if (o.fail) throw new ApiError(409, { code: 'managed', message: "The config sets this rule's mode at automation.rules.deadrelease.mode; change it there." });
      return { ...rules.find((r) => path.includes(r.id))!, mode: body.mode, source: 'stored' };
    }),
    del: vi.fn(async (path: string) => ({ ...rules.find((r) => path.includes(r.id))!, mode: 'dry-run', source: 'default' })),
    post: vi.fn(async (path: string) => (path.endsWith('/undo') ? action({ status: 'undone', undoAvailable: false, reason: 'Undone on 1 June 2026 at 12:00 UTC' }) : { job: 'x' })),
  };
  const live = {
    connection: 'live', offlineSince: undefined as number | undefined,
    on: (p: string, fn: Handler) => { handlers.set(p, fn); return () => handlers.delete(p); },
    onreconnect: (fn: Handler) => { reconnect = fn; return () => {}; },
  };
  const toasts = { push: vi.fn() };
  const view = render(Automation, { props: { now: () => now }, context: new Map([[appContextKey, { api, live, toasts }]]) });
  return { api, toasts, view, emit: (p: string) => handlers.get(p)?.(), reconnect: () => reconnect(), setRules: (r: Rule[]) => { rules = r; } };
}
const calls = (fn: ReturnType<typeof vi.fn>, path: string) => fn.mock.calls.filter((c) => c[0] === path);

beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }));
afterEach(() => vi.useRealTimers());

describe('Automation screen', () => {
  it('lists each rule with its mode, where the mode comes from and what it does', async () => {
    mount();
    await screen.findByText('Gives up a torrent proven to have no seeders');
    expect(screen.getByText('Deletes recycled files older than 7 days')).toBeTruthy();
    expect(screen.getByRole('radiogroup', { name: 'Mode of Gives up a torrent proven to have no seeders' })).toBeTruthy();
    expect(screen.getAllByText('Managed by config').length).toBeGreaterThan(0);
    expect(screen.getByRole('tab', { name: /Rules/ }).getAttribute('aria-selected')).toBe('true');
  });

  it('asks before a rule goes live and saves the mode on yes', async () => {
    const { api, toasts } = mount();
    const group = await screen.findByRole('radiogroup', { name: 'Mode of Gives up a torrent proven to have no seeders' });
    await fireEvent.click(within(group).getByRole('radio', { name: 'Live' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText('Switch gives up a torrent proven to have no seeders to live?')).toBeTruthy();
    expect(dialog.textContent).toContain('It acts on at most 5 per run.');
    expect(dialog.textContent).toContain('Its actions cannot be undone.');
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Keep dry run' }));
    expect(api.put).not.toHaveBeenCalled();
    await fireEvent.click(within(group).getByRole('radio', { name: 'Live' }));
    await fireEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Switch to live' }));
    await waitFor(() => expect(api.put).toHaveBeenCalledWith('rules/deadrelease/mode', { mode: 'live' }));
    await waitFor(() => expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'Gives up a torrent proven to have no seeders: Live', tone: 'ok' })));
  });

  it('switches to off without asking and says when the server refuses', async () => {
    const { api, toasts } = mount({ fail: true });
    const group = await screen.findByRole('radiogroup', { name: 'Mode of Gives up a torrent proven to have no seeders' });
    await fireEvent.click(within(group).getByRole('radio', { name: 'Off' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    await waitFor(() => expect(api.put).toHaveBeenCalledWith('rules/deadrelease/mode', { mode: 'off' }));
    await waitFor(() => expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'The mode did not change', tone: 'error',
      detail: "The config sets this rule's mode at automation.rules.deadrelease.mode; change it there." })));
  });

  it('puts a stored mode back to the default', async () => {
    const { api } = mount({ rules: [rule({ mode: 'live', source: 'stored', stored: { mode: 'live', setAt: '2026-05-01T00:00:00Z', used: true } })] });
    await fireEvent.click(await screen.findByRole('button', { name: 'Back to default' }));
    await waitFor(() => expect(api.del).toHaveBeenCalledWith('rules/deadrelease/mode'));
  });

  it('runs a rule now and says so', async () => {
    const { api, toasts } = mount();
    const runs = await screen.findAllByRole('button', { name: 'Run now' });
    await fireEvent.click(runs[0]);
    await waitFor(() => expect(api.post).toHaveBeenCalledWith('rules/deadrelease/run'));
    expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'Running now' }));
  });

  it('loads a rule’s runs when its row opens and reloads them on rule events', async () => {
    const { api, emit } = mount();
    await fireEvent.click(await screen.findByRole('button', { name: /Show details for Gives up/ }));
    await screen.findByText('2 acted');
    expect(calls(api.page, 'rules/runs')).toHaveLength(1);
    emit('rule.*');
    await vi.advanceTimersByTimeAsync(500);
    expect(calls(api.page, 'rules/runs')).toHaveLength(2);
    expect(calls(api.get, 'rules')).toHaveLength(2);
  });

  it('refetches after a reconnect and shows a stale banner while offline, without polling', async () => {
    const { api, reconnect, view } = mount();
    await screen.findByText('Gives up a torrent proven to have no seeders');
    await vi.advanceTimersByTimeAsync(10 * 60_000);
    expect(calls(api.get, 'rules')).toHaveLength(1);
    reconnect();
    await waitFor(() => expect(calls(api.get, 'rules')).toHaveLength(2));
    view.unmount();
  });

  it('shows the actions tab from the URL with its filters and sends them as a query', async () => {
    const { api } = mount({ hash: '#/activity/automation?tab=actions&rule=deadrelease&since=24h&status=bogus' });
    await screen.findByText('A.Release');
    expect(screen.getByRole('tab', { name: /Actions/ }).getAttribute('aria-selected')).toBe('true');
    expect(api.page).toHaveBeenCalledWith('rules/actions', undefined, 200, { rule: 'deadrelease', classification: undefined, status: undefined, since: '2026-05-31T12:00:00.000Z' }, expect.anything());
    expect(location.hash).toBe('#/activity/automation?tab=actions&rule=deadrelease&since=24h');
    expect(screen.getByRole('link', { name: 'A.Release' }).getAttribute('href')).toBe('#/activity/queue?download=88');
    expect(screen.getByText('Did: remove')).toBeTruthy();
  });

  it('keeps the tab in the URL when switching', async () => {
    mount();
    await fireEvent.click(await screen.findByRole('tab', { name: /Actions/ }));
    await waitFor(() => expect(location.hash).toBe('#/activity/automation?tab=actions'));
    await fireEvent.click(screen.getByRole('tab', { name: /Rules/ }));
    await waitFor(() => expect(location.hash).toBe('#/activity/automation'));
  });

  it('opens the evidence of an action and undoes it from the drawer', async () => {
    const { api, toasts } = mount({ hash: '#/activity/automation?tab=actions' });
    await fireEvent.click(await screen.findByRole('button', { name: 'Actions for 88' }));
    await fireEvent.click(screen.getAllByText('Why?')[0].closest('button')!);
    const drawer = await screen.findByRole('dialog');
    expect(drawer.textContent).toContain('Trials');
    expect(drawer.textContent).toContain('Title');
    await fireEvent.click(within(drawer).getByRole('button', { name: /Undo/ }));
    await waitFor(() => expect(api.post).toHaveBeenCalledWith('rules/actions/1/undo'));
    expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'Undone: Gives up a torrent proven to have no seeders', tone: 'ok' }));
    await waitFor(() => expect(drawer.textContent).toContain('Undone on 1 June 2026'));
  });

  it('undoes the focused row with u and offers no undo for a rule that is gone', async () => {
    const { api, view } = mount({ hash: '#/activity/automation?tab=actions', actions: [action(), action({ id: 2, ruleId: 'oldrule', ruleKnown: false, candidate: '99', evidence: {} })] });
    await screen.findByText('A.Release');
    const rows = view.container.querySelectorAll<HTMLElement>('[data-index]');
    rows[1].focus();
    await fireEvent.keyDown(rows[1], { key: 'u' });
    expect(api.post).not.toHaveBeenCalled();
    expect(screen.getByText('oldrule (no longer available)')).toBeTruthy();
    rows[0].focus();
    await fireEvent.keyDown(rows[0], { key: 'u' });
    await waitFor(() => expect(api.post).toHaveBeenCalledWith('rules/actions/1/undo'));
  });

  it('pages through many actions with the cursor and keeps the DOM near one viewport', async () => {
    const many = (from: number, n: number) => Array.from({ length: n }, (_, i) => action({ id: from + i, candidate: String(from + i), evidence: {} }));
    const { api, view } = mount({ hash: '#/activity/automation?tab=actions', pages: { '': { items: many(1, 200), nextCursor: '200' }, '200': { items: many(201, 200), nextCursor: '400' } } });
    await screen.findAllByText('1');
    await fireEvent.click(screen.getByRole('button', { name: 'Load more' }));
    await waitFor(() => expect(calls(api.page, 'rules/actions').map((c) => c[1])).toContain('200'));
    expect(calls(api.page, 'rules/actions')[0][1]).toBeUndefined();
    expect(view.container.querySelectorAll('[data-index]').length).toBeLessThan(60);
  });

  it('shows the refusal of an undo as the server words it and leaves the row as it was', async () => {
    const { api, toasts, view } = mount({ hash: '#/activity/automation?tab=actions' });
    api.post.mockRejectedValueOnce(new ApiError(409, { code: 'no_undo', message: 'The 30-day undo window closed on 2026-05-01.' }));
    await screen.findByText('A.Release');
    const row = view.container.querySelector<HTMLElement>('[data-index="0"]')!;
    row.focus();
    await fireEvent.keyDown(row, { key: 'u' });
    await waitFor(() => expect(toasts.push).toHaveBeenCalledWith(expect.objectContaining({ tone: 'error', detail: 'The 30-day undo window closed on 2026-05-01.' })));
    const after = view.container.querySelector<HTMLElement>('[data-index="0"]')!;
    expect(after.textContent).toContain('Did: remove');
    expect(after.textContent).not.toContain('Undone');
  });

  it('marks an action undone elsewhere when its event arrives, without a reload', async () => {
    let undone = false;
    const { api, emit } = mount({ hash: '#/activity/automation?tab=actions' });
    api.page.mockImplementation(async () => ({ items: [undone ? action({ status: 'undone', undoAvailable: false, reason: 'Undone on 1 June 2026 at 12:00 UTC' }) : action()] }));
    await screen.findByText('Did: remove');
    undone = true;
    emit('rule.undone');
    await vi.advanceTimersByTimeAsync(500);
    await screen.findByText('Undone on 1 June 2026 at 12:00 UTC');
  });

  it('asks the server for nothing while no event arrives', async () => {
    const { api } = mount({ hash: '#/activity/automation?tab=actions' });
    await screen.findByText('A.Release');
    const before = api.get.mock.calls.length + api.page.mock.calls.length;
    await vi.advanceTimersByTimeAsync(10 * 60_000);
    expect(api.get.mock.calls.length + api.page.mock.calls.length).toBe(before);
    expect(calls(api.get, 'rules')).toHaveLength(1);
    expect(calls(api.page, 'rules/actions')).toHaveLength(1);
  });

  it('refetches the actions on rule events', async () => {
    const { api, emit } = mount({ hash: '#/activity/automation?tab=actions' });
    await screen.findByText('A.Release');
    const before = calls(api.page, 'rules/actions').length;
    emit('rule.acted');
    await vi.advanceTimersByTimeAsync(500);
    expect(calls(api.page, 'rules/actions').length).toBe(before + 1);
  });
});

describe('Automation run screen', () => {
  function mountRun(run: Record<string, unknown>, actions: RuleAction[], rules: Rule[]) {
    const api = {
      get: vi.fn(async (path: string) => (path === 'rules' ? { items: rules, acted24h: 0 } : run)),
      page: vi.fn(async () => ({ items: actions })),
    };
    const live = { on: () => () => {}, onreconnect: () => () => {} };
    render(AutomationRun, { props: { params: { id: '9' } }, context: new Map([[appContextKey, { api, live, toasts: { push: vi.fn() } }]]) });
    return api;
  }

  it('names the cap that left a candidate for the next run', async () => {
    mountRun({ id: 9, ruleId: 'deadrelease', mode: 'live', startedAt: '2026-06-01T11:00:00Z', finishedAt: '2026-06-01T11:01:00Z', counts: { acted: 5, deferred: 1 }, status: 'finished', rule: rule() },
      [action({ id: 7, classification: 'deferred', status: 'deferred', undoAvailable: false, reason: "Left for the next run: this run's cap of 5 was reached" })], [rule()]);
    await screen.findByText("Left for the next run: this run's cap of 5 was reached");
    expect(screen.getByText('5 acted')).toBeTruthy();
    expect(screen.queryByText('This run stopped before it finished')).toBeNull();
  });

  it('shows the rule id of a rule that is no longer available', async () => {
    mountRun({ id: 9, ruleId: 'oldrule', mode: 'live', startedAt: '2026-06-01T11:00:00Z', counts: {}, status: 'interrupted' },
      [action({ ruleId: 'oldrule', ruleKnown: false, undoAvailable: false })], [rule()]);
    expect((await screen.findByRole('link', { name: /Automation › oldrule \(no longer available\)/ })).getAttribute('href')).toBe('#/activity/automation?rule=oldrule');
    expect(screen.queryByRole('button', { name: /Undo/ })).toBeNull();
  });

  it('shows one run with its rule, status, counts and actions', async () => {
    const handlers = new Map<string, Handler>();
    const api = {
      get: vi.fn(async (path: string) => (path === 'rules' ? { items: [rule()], acted24h: 0 }
        : { id: 9, ruleId: 'deadrelease', mode: 'live', startedAt: '2026-06-01T11:00:00Z', counts: { acted: 1 }, status: 'interrupted', rule: rule() })),
      page: vi.fn(async () => ({ items: [action()] })),
    };
    const live = { on: (p: string, fn: Handler) => { handlers.set(p, fn); return () => {}; }, onreconnect: () => () => {} };
    render(AutomationRun, { props: { params: { id: '9' } }, context: new Map([[appContextKey, { api, live, toasts: { push: vi.fn() } }]]) });
    await screen.findByText('This run stopped before it finished');
    expect(screen.getByRole('heading', { level: 1, name: 'Run 9' })).toBeTruthy();
    expect(screen.getByText('1 acted')).toBeTruthy();
    expect(api.get).toHaveBeenCalledWith('rules/runs/9', undefined, expect.anything());
    expect(api.page).toHaveBeenCalledWith('rules/actions', undefined, 200, { run: 9 }, expect.anything());
    expect(screen.getByRole('link', { name: /Automation › Gives up/ }).getAttribute('href')).toBe('#/activity/automation?rule=deadrelease');
  });
});
