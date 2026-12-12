// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import Backups from './Backups.svelte';
import { appContextKey } from '../../context.svelte';
import { ApiError } from '../../api/client';
import type { BackupArchive, BackupList, BackupSchedule } from '../../api/types';

const schedule: BackupSchedule = {
  enabled: true, intervalSeconds: 604_800, keep: 4, nextRun: new Date(Date.now() + 6 * 86_400_000 + 3_600_000).toISOString(),
  intervalKey: 'data.backups.interval', keepKey: 'data.backups.keep', source: 'file',
};
const archive = (name: string, o: Partial<BackupArchive> = {}): BackupArchive => ({
  name, kind: 'scheduled', createdAt: '2026-12-08T03:15:00Z', sizeBytes: 18_874_368, lootarrVersion: '0.17.0', schemaVersion: 510,
  restorable: true, pendingRestore: false, ...o,
});
const newest = archive('lootarr-20261208T031500Z-scheduled.tar.gz');
const manual = archive('lootarr-20261205T101500Z-manual.tar.gz', { kind: 'manual' });
const premig = archive('lootarr-pre-v500-20261201T101500.db', { kind: 'pre-migration', restorable: false });
const list = (o: Partial<BackupList> = {}): BackupList => ({ schedule, freeBytes: 5e10, archives: [newest, manual, premig], ...o });

type Call = { method: string; path: string };
function mount(first: BackupList | Error, o: { connection?: string; fail?: Record<string, Error> } = {}) {
  let current = first;
  const calls: Call[] = [];
  const handlers = new Map<string, () => void>();
  const answer = (method: string, path: string) => {
    calls.push({ method, path });
    const err = o.fail?.[`${method} ${path}`];
    return err ? Promise.reject(err) : Promise.resolve(undefined);
  };
  const api = {
    get: vi.fn(async () => {
      calls.push({ method: 'GET', path: 'system/backups' });
      if (current instanceof Error) throw current;
      return current;
    }),
    post: vi.fn((path: string) => answer('POST', path)),
    del: vi.fn((path: string) => answer('DELETE', path)),
    raw: vi.fn((method: string, path: string) => answer(method, path)),
    url: (path: string) => `/api/v1/${path}`,
  };
  const live = { connection: o.connection ?? 'live', on: (p: string, fn: () => void) => { handlers.set(p, fn); return () => handlers.delete(p); }, onreconnect: () => () => {} };
  const toasts = { push: vi.fn() };
  render(Backups, { context: new Map([[appContextKey, { api, live, toasts }]]) });
  return { api, calls, toasts, handlers, set: (l: BackupList | Error) => { current = l; } };
}
const loaded = () => screen.findByText('lootarr-20261208T031500Z-scheduled.tar.gz');
const gets = (calls: Call[]) => calls.filter((c) => c.method === 'GET').length;

/** The action menu panel of a row (a popover, hidden until opened). */
const menuOf = (name: string) => document.querySelector<HTMLElement>(`[role="group"][aria-label="Actions for ${name}"]`)!;

/** Opens a row's action menu entry. */
async function choose(name: string, action: string) {
  await fireEvent.click(within(menuOf(name)).getByRole('button', { name: action, hidden: true }));
}
const confirmWith = (label: string) => fireEvent.click(screen.getByRole('button', { name: label }));

afterEach(() => vi.restoreAllMocks());

describe('System › Backups', () => {
  it('lists the archives with their kinds, the schedule and the secrets warning', async () => {
    mount(list());
    await loaded();
    expect(screen.getByText('Backups')).toBeTruthy();
    expect(screen.getByText('Manual')).toBeTruthy();
    expect(screen.getByText('Before migration')).toBeTruthy();
    expect(screen.getByText('Every week · keeps 4 scheduled backups')).toBeTruthy();
    expect(screen.getByText(/anyone with an archive can read every password and API key lootarr stores/)).toBeTruthy();
    expect(screen.getByText(/3 backups · .* free/)).toBeTruthy();
  });

  it('says when the first scheduled backup runs on an empty list', async () => {
    mount(list({ archives: [] }));
    expect(await screen.findByText('No backups yet')).toBeTruthy();
    expect(screen.getByText('The first scheduled one runs in 6 days.')).toBeTruthy();
  });

  it('explains how to turn the schedule on when it is off', async () => {
    mount(list({ archives: [], schedule: { ...schedule, enabled: false } }));
    expect(await screen.findByText('Scheduled backups are off; set data.backups.interval to turn them on.')).toBeTruthy();
    expect(screen.getByText('Back up now to write the first one.')).toBeTruthy();
  });

  it('starts a backup and shows its progress as the first row', async () => {
    const m = mount(list());
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: 'Back up now' }));
    await waitFor(() => expect(m.calls).toContainEqual({ method: 'POST', path: 'system/backups' }));
    expect(m.toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'Backup started', tone: 'ok' }));
    m.set(list({ command: { id: 'c', name: 'backup', state: 'running', progress: 42, message: 'Copying the database', startedAt: '2026-12-08T12:00:00Z' } }));
    m.handlers.get('command.updated')?.();
    expect(await screen.findByRole('progressbar', { name: 'Backing up' })).toBeTruthy();
  });

  it('says why a backup did not start', async () => {
    const m = mount(list(), { fail: { 'POST system/backups': new ApiError(507, { code: 'insufficient_space', message: 'not enough free space' }) } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: 'Back up now' }));
    await waitFor(() => expect(m.toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'The backup did not start', detail: 'not enough free space', tone: 'error' })));
  });

  it('shows the outcome of the last backup', async () => {
    mount(list({ command: { id: 'c', name: 'backup', state: 'completed', progress: 100, startedAt: '2026-12-08T12:00:00Z', result: { file: 'x.tar.gz', sizeBytes: 1000 } } }));
    expect(await screen.findByText('Backup written: x.tar.gz (1.0 KB)')).toBeTruthy();
  });

  it('asks before a download and then saves the archive', async () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    const m = mount(list());
    await loaded();
    await choose(newest.name, 'Download');
    expect(screen.getByText(/anyone with the file can read every password and API key/)).toBeTruthy();
    await confirmWith('Download');
    await waitFor(() => expect(click).toHaveBeenCalledOnce());
    expect(m.calls).toContainEqual({ method: 'HEAD', path: `system/backups/${newest.name}` });
    expect((click.mock.contexts[0] as HTMLAnchorElement).getAttribute('href')).toBe(`/api/v1/system/backups/${newest.name}`);
  });

  it('explains a refused download and saves nothing', async () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    const m = mount(list(), { fail: { [`HEAD system/backups/${newest.name}`]: new ApiError(403, { code: 'http_403', message: 'Forbidden' }) } });
    await loaded();
    await choose(newest.name, 'Download');
    await confirmWith('Download');
    await waitFor(() => expect(m.toasts.push).toHaveBeenCalledWith(expect.objectContaining({ detail: 'Sign in with your password or use the API key to download a backup.', tone: 'error' })));
    expect(click).not.toHaveBeenCalled();
  });

  it('warns before deleting the newest archive and deletes it', async () => {
    const m = mount(list());
    await loaded();
    await choose(newest.name, 'Delete');
    expect(screen.getByText('This is your newest backup; the next one is the most recent copy of your data.')).toBeTruthy();
    await confirmWith('Delete backup');
    await waitFor(() => expect(m.calls).toContainEqual({ method: 'DELETE', path: `system/backups/${newest.name}` }));
    expect(m.toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: `${newest.name} deleted`, tone: 'ok' }));
  });

  it('deletes an older archive without the newest warning', async () => {
    mount(list());
    await loaded();
    await choose(manual.name, 'Delete');
    expect(screen.queryByText(/This is your newest backup/)).toBeNull();
  });

  it('refreshes on backup events', async () => {
    const m = mount(list());
    await loaded();
    const before = gets(m.calls);
    m.handlers.get('backup.*')?.();
    await waitFor(() => expect(gets(m.calls)).toBeGreaterThan(before), { timeout: 1000 });
  });

  it('offers a retry when the list does not load', async () => {
    const m = mount(new ApiError(500, { code: 'internal', message: 'database is locked' }));
    expect(await screen.findByText('database is locked')).toBeTruthy();
    m.set(list());
    await fireEvent.click(screen.getByRole('button', { name: /retry/i }));
    await loaded();
  });

  it('notes the last update while live updates are offline', async () => {
    mount(list(), { connection: 'offline' });
    await loaded();
    expect(await screen.findByText(/^Last updated .*; the list refreshes once lootarr answers again\.$/)).toBeTruthy();
  });
});

describe('System › Backups restore', () => {
  it('asks, keeps the current data and marks the archive for the next start', async () => {
    const m = mount(list());
    await loaded();
    await choose(newest.name, 'Restore on next start');
    expect(screen.getByText('lootarr keeps the current data as a Before restore backup.')).toBeTruthy();
    await confirmWith('Restore on next start');
    await waitFor(() => expect(m.calls).toContainEqual({ method: 'POST', path: `system/backups/${newest.name}/restore` }));
    expect(m.toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'Restore set for the next start', tone: 'ok' }));
  });

  it('cannot restore a database copy', async () => {
    mount(list());
    await loaded();
    expect((within(menuOf(premig.name)).getByRole('button', { name: 'Restore on next start', hidden: true }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('shows a pending restore and cancels it', async () => {
    const m = mount(list({ archives: [{ ...newest, pendingRestore: true }, manual], restore: { state: 'pending', archive: newest.name, requestedAt: '2026-12-08T11:00:00Z', requestedBy: 'user' } }));
    expect(await screen.findByText('Restore pending: restart lootarr to apply')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: 'Cancel restore' }));
    await waitFor(() => expect(m.calls).toContainEqual({ method: 'DELETE', path: 'system/backups/restore' }));
    expect(m.toasts.push).toHaveBeenCalledWith(expect.objectContaining({ message: 'Restore cancelled', tone: 'ok' }));
  });

  it('names the archive and the reason of a failed restore', async () => {
    mount(list({ restore: { state: 'failed', archive: manual.name, requestedAt: '2026-12-08T11:00:00Z', requestedBy: 'user', error: 'the archive is damaged' } }));
    expect(await screen.findByText(`Restore of ${manual.name} failed`)).toBeTruthy();
    expect(screen.getByText(/the archive is damaged\. lootarr kept the current data\./)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Cancel restore' })).toBeNull();
  });

  it('notes a finished restore', async () => {
    mount(list({ restore: { state: 'done', archive: manual.name, requestedAt: '2026-12-08T11:00:00Z', requestedBy: 'user', finishedAt: '2026-12-08T11:05:00Z' } }));
    expect(await screen.findByText(new RegExp(`^Restored from ${manual.name} at `))).toBeTruthy();
  });
});
