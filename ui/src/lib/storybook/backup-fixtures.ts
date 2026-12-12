// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Fixtures for the System › Backups stories: archives of every kind, the weekly schedule on and
// off, a backup in progress and each restore outcome.
import type { BackupArchive, BackupList, BackupSchedule, CommandState, RestoreRecord } from '../../app/api/types';
import { NOW } from './fixtures';

const day = 86_400_000;
const at = (ms: number) => new Date(NOW + ms).toISOString();
const stamp = (ms: number) => at(ms).replace(/[-:]/g, '').replace(/\.\d+/, '');

const archive = (ago: number, kind: BackupArchive['kind'], sizeBytes: number, o: Partial<BackupArchive> = {}): BackupArchive => ({
  name: kind === 'pre-migration' ? `lootarr-pre-v500-${stamp(-ago).slice(0, 15)}.db` : `lootarr-${stamp(-ago)}-${kind}.tar.gz`,
  kind, createdAt: at(-ago), sizeBytes, lootarrVersion: '0.17.0', schemaVersion: 510, restorable: kind !== 'pre-migration', pendingRestore: false, ...o,
});

export const backupArchives: BackupArchive[] = [
  archive(0.2 * day, 'manual', 18_874_368),
  archive(2 * day, 'scheduled', 18_612_224),
  archive(6 * day, 'pre-restore', 18_350_080),
  archive(9 * day, 'scheduled', 17_825_792, { lootarrVersion: '0.16.2', schemaVersion: 500 }),
  archive(9.5 * day, 'pre-migration', 52_428_800, { lootarrVersion: '0.16.2', schemaVersion: 500 }),
  archive(16 * day, 'scheduled', 17_301_504, { lootarrVersion: '0.16.2', schemaVersion: 500 }),
];

export const scheduleOn: BackupSchedule = {
  enabled: true, intervalSeconds: 604_800, keep: 4, nextRun: at(6 * day), intervalKey: 'data.backups.interval', keepKey: 'data.backups.keep', source: 'file',
};
export const scheduleOff: BackupSchedule = { ...scheduleOn, enabled: false, intervalSeconds: 0, nextRun: undefined };

export const runningBackup: CommandState = {
  id: 'k3m9', name: 'backup', state: 'running', progress: 42, message: 'Copying the database', startedAt: at(-20_000),
};

const restore = (o: Partial<RestoreRecord>): RestoreRecord => ({
  state: 'pending', archive: backupArchives[1].name, requestedAt: at(-3_600_000), requestedBy: 'user', ...o,
});
export const restorePending = restore({});
export const restoreFailed = restore({ state: 'failed', finishedAt: at(-600_000), error: 'the archive is damaged: the database copy does not match its checksum' });
export const restoreDone = restore({ state: 'done', finishedAt: at(-600_000), beforeArchive: backupArchives[2].name, fromVersion: '0.17.0', schemaVersion: 510 });

export const backupList = (o: Partial<BackupList> = {}): BackupList => ({
  schedule: scheduleOn, freeBytes: 51_539_607_552, archives: backupArchives, ...o,
});
