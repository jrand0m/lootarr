// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { ApiError } from './api/client';
import type { BackupArchive, BackupSchedule, CommandState, RestoreRecord } from './api/types';
import { formatAbsolute } from '../lib/format/time';
import {
  archiveActions, archivePath, backupsPath, restorePath, deleteConfirm, downloadConfirm, downloadErrorText, emptyHint, intervalText,
  isNewest, kindLabel, kindTone, markRestorePath, progressText, restoreConfirm, restoreNote, restoredItems, scheduleText,
} from './backups';

const NOW = new Date('2026-12-08T12:00:00Z');
const archive = (o: Partial<BackupArchive> = {}): BackupArchive => ({
  name: 'lootarr-20261208T031500Z-scheduled.tar.gz', kind: 'scheduled', createdAt: '2026-12-08T03:15:00Z', sizeBytes: 18_874_368,
  lootarrVersion: '0.17.0', schemaVersion: 510, restorable: true, pendingRestore: false, ...o,
});
const schedule = (o: Partial<BackupSchedule> = {}): BackupSchedule => ({
  enabled: true, intervalSeconds: 604_800, keep: 4, nextRun: '2026-12-14T12:00:00Z', intervalKey: 'data.backups.interval', keepKey: 'data.backups.keep', source: 'file', ...o,
});
const command = (o: Partial<CommandState> = {}): CommandState => ({
  id: 'k3', name: 'backup', state: 'running', progress: 42, message: 'Copying the database', startedAt: '2026-12-08T12:00:00Z', ...o,
});
const record = (o: Partial<RestoreRecord> = {}): RestoreRecord => ({
  state: 'pending', archive: 'lootarr-20261201T031500Z-scheduled.tar.gz', requestedAt: '2026-12-08T11:00:00Z', requestedBy: 'user', ...o,
});

describe('backup API paths', () => {
  it('names the list, each archive, its restore mark and the restore record', () => {
    expect(backupsPath).toBe('system/backups');
    expect(archivePath('lootarr-a b.tar.gz')).toBe('system/backups/lootarr-a%20b.tar.gz');
    expect(markRestorePath('x.tar.gz')).toBe('system/backups/x.tar.gz/restore');
    expect(restorePath).toBe('system/backups/restore');
  });
});

describe('archive kinds', () => {
  it('labels every kind and keeps an unknown one readable', () => {
    expect(['scheduled', 'manual', 'pre-restore', 'pre-migration'].map((k) => kindLabel(k))).toEqual(['Scheduled', 'Manual', 'Before restore', 'Before migration']);
    expect(kindLabel('other')).toBe('other');
  });

  it('gives each kind its own tone', () => {
    expect(kindTone('scheduled')).toBe('info');
    expect(kindTone('manual')).toBe('neutral');
    expect(kindTone('pre-restore')).toBe('warn');
    expect(kindTone('pre-migration')).toBe('neutral');
    expect(kindTone('other')).toBe('neutral');
  });

  it('flags only the first archive of the list as the newest', () => {
    const list = [archive({ name: 'b' }), archive({ name: 'a' })];
    expect(isNewest(list, list[0])).toBe(true);
    expect(isNewest(list, list[1])).toBe(false);
    expect(isNewest([], list[0])).toBe(false);
  });
});

describe('schedule text', () => {
  it('reads the interval in words', () => {
    expect(intervalText(604_800)).toBe('Every week');
    expect(intervalText(1_209_600)).toBe('Every 2 weeks');
    expect(intervalText(86_400)).toBe('Every day');
    expect(intervalText(259_200)).toBe('Every 3 days');
    expect(intervalText(3_600)).toBe('Every hour');
    expect(intervalText(43_200)).toBe('Every 12 hours');
    expect(intervalText(5_400)).toBe('Every 90 minutes');
  });

  it('says how often and how many are kept, or how to turn it on', () => {
    expect(scheduleText(schedule())).toBe('Every week · keeps 4 scheduled backups');
    expect(scheduleText(schedule({ intervalSeconds: 86_400, keep: 1 }))).toBe('Every day · keeps 1 scheduled backup');
    expect(scheduleText(schedule({ enabled: false }))).toBe('Scheduled backups are off; set data.backups.interval to turn them on.');
  });

  it('says when the first scheduled backup runs on an empty list', () => {
    expect(emptyHint(schedule(), NOW)).toBe('The first scheduled one runs in 6 days.');
    expect(emptyHint(schedule({ nextRun: '2026-12-09T12:00:00Z' }), NOW)).toBe('The first scheduled one runs in 1 day.');
    expect(emptyHint(schedule({ nextRun: '2026-12-08T17:00:00Z' }), NOW)).toBe('The first scheduled one runs in 5 hours.');
    expect(emptyHint(schedule({ nextRun: '2026-12-08T13:00:00Z' }), NOW)).toBe('The first scheduled one runs in 1 hour.');
    expect(emptyHint(schedule({ nextRun: '2026-12-08T12:20:00Z' }), NOW)).toBe('The first scheduled one runs within the hour.');
    expect(emptyHint(schedule({ nextRun: undefined }), NOW)).toBe('The first scheduled one runs soon.');
    expect(emptyHint(schedule({ enabled: false }), NOW)).toBe('Back up now to write the first one.');
  });
});

describe('confirm texts', () => {
  it('warns that a download holds every stored secret', () => {
    expect(downloadConfirm(archive())).toEqual({
      title: 'Download lootarr-20261208T031500Z-scheduled.tar.gz?',
      consequences: [
        'The archive holds the secret key, so anyone with the file can read every password and API key lootarr stores.',
        'Keep the copy as safe as the data folder.',
      ],
      confirmLabel: 'Download',
      undoable: true,
    });
  });

  it('deletes for good and warns for the newest archive', () => {
    const plain = deleteConfirm(archive(), false);
    expect(plain.title).toBe('Delete lootarr-20261208T031500Z-scheduled.tar.gz?');
    expect(plain.confirmLabel).toBe('Delete backup');
    expect(plain.consequences).toEqual(['The archive file is removed from the backups folder.']);
    expect(plain.undoable).toBe(false);
    const newest = deleteConfirm(archive(), true);
    expect(newest.consequences).toHaveLength(2);
    expect(newest.consequences[1]).toBe('This is your newest backup; the next one is the most recent copy of your data.');
  });

  it('keeps the current data and asks for a restart on restore', () => {
    const c = restoreConfirm(archive());
    expect(c.title).toBe('Restore lootarr-20261208T031500Z-scheduled.tar.gz on next start?');
    expect(c.confirmLabel).toBe('Restore on next start');
    expect(c.consequences).toEqual([
      'lootarr keeps the current data as a Before restore backup.',
      'The restore runs the next time lootarr starts; restart it to apply.',
    ]);
    expect(c.undoable).toBe('Cancel the restore any time before the restart.');
  });
});

describe('archive actions', () => {
  it('offers download, restore and delete', () => {
    expect(archiveActions(archive()).map((a) => [a.id, a.label, a.icon, !!a.disabled, !!a.danger])).toEqual([
      ['download', 'Download', 'arrow-down', false, false], ['restore', 'Restore on next start', 'refresh', false, false], ['delete', 'Delete', 'trash', false, true],
    ]);
  });

  it('cannot restore a database copy or delete the pending restore archive', () => {
    expect(archiveActions(archive({ kind: 'pre-migration', restorable: false })).find((a) => a.id === 'restore')?.disabled).toBe(true);
    const pending = archiveActions(archive({ pendingRestore: true }));
    expect(pending.find((a) => a.id === 'delete')?.disabled).toBe(true);
    expect(pending.find((a) => a.id === 'restore')?.disabled).toBe(true);
  });
});

describe('progress and outcomes', () => {
  it('reads a command as one line', () => {
    expect(progressText(command())).toBe('Copying the database · 42%');
    expect(progressText(command({ message: undefined }))).toBe('Backing up · 42%');
    expect(progressText(command({ state: 'completed', progress: 100, result: { file: 'x.tar.gz', sizeBytes: 18_874_368 } }))).toBe('Backup written: x.tar.gz (18.9 MB)');
    expect(progressText(command({ state: 'completed', result: undefined }))).toBe('Backup written');
    expect(progressText(command({ state: 'completed', result: { file: 'y.tar.gz' } }))).toBe('Backup written: y.tar.gz (0 B)');
    expect(progressText(command({ state: 'failed', message: 'not enough free space' }))).toBe('The backup failed: not enough free space');
    expect(progressText(command({ state: 'failed', message: undefined }))).toBe('The backup failed');
  });

  it('explains a refused download in plain words', () => {
    expect(downloadErrorText(new ApiError(403, { code: 'http_403', message: 'Forbidden' }))).toBe('Sign in with your password or use the API key to download a backup.');
    expect(downloadErrorText(new ApiError(404, { code: 'not_found', message: 'no such backup' }))).toBe('no such backup');
  });
});

describe('restore notes', () => {
  it('says a restore waits for the restart', () => {
    const n = restoreNote(record());
    expect(n).toEqual({ tone: 'info', title: 'Restore pending: restart lootarr to apply',
      text: 'lootarr restores lootarr-20261201T031500Z-scheduled.tar.gz the next time it starts.', cancel: true });
    expect(restoreNote(record({ state: 'applying' }))?.cancel).toBe(false);
  });

  it('names the archive and the reason of a failed restore', () => {
    expect(restoreNote(record({ state: 'failed', error: 'the archive is damaged' }))).toEqual({ tone: 'error',
      title: 'Restore of lootarr-20261201T031500Z-scheduled.tar.gz failed',
      text: 'the archive is damaged. lootarr kept the current data.', cancel: false });
    expect(restoreNote(record({ state: 'failed' }))?.text).toBe('lootarr kept the current data.');
  });

  it('notes when and from what lootarr was restored', () => {
    const at = '2026-12-08T11:30:00Z';
    expect(restoreNote(record({ state: 'done', finishedAt: at }))).toEqual({ tone: 'ok',
      title: `Restored from lootarr-20261201T031500Z-scheduled.tar.gz at ${formatAbsolute(new Date(at))}`, text: '', cancel: false });
    expect(restoreNote(record({ state: 'done' }))?.title).toBe('Restored from lootarr-20261201T031500Z-scheduled.tar.gz');
    expect(restoreNote(undefined)).toBeUndefined();
  });

  it('gives About its "Last restore" rows only after a restore', () => {
    const at = '2026-12-08T11:30:00Z';
    expect(restoredItems(record({ state: 'done', finishedAt: at, beforeArchive: 'lootarr-20261208T113000Z-pre-restore.tar.gz' }))).toEqual([
      { key: 'restored', label: 'Last restore', value: `Restored from lootarr-20261201T031500Z-scheduled.tar.gz at ${formatAbsolute(new Date(at))}` },
      { key: 'before', label: 'Data before it', value: 'lootarr-20261208T113000Z-pre-restore.tar.gz', mono: true },
    ]);
    expect(restoredItems(record({ state: 'done' }))).toHaveLength(1);
    expect(restoredItems(record())).toEqual([]);
    expect(restoredItems(undefined)).toEqual([]);
  });
});
