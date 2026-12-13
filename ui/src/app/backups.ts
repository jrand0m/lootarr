// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// System › Backups: the paths, words and choices the page shows for archives, the schedule, a
// running backup and a restore. Pure: callers pass `now`.
import type { ApiError } from './api/client';
import type { BackupArchive, BackupSchedule, CommandState, RestoreRecord } from './api/types';
import type { ActionItem } from '../lib/components/molecules/ActionMenu/ActionMenu.svelte';
import type { Property } from '../lib/components/molecules/PropertyList/PropertyList.svelte';
import type { Tone } from '../lib/tokens';
import { formatAbsolute } from '../lib/format/time';
import { formatBytes } from '../lib/format/quantity';

export const backupsPath = 'system/backups';
export const archivePath = (name: string) => `${backupsPath}/${encodeURIComponent(name)}`;
export const markRestorePath = (name: string) => `${archivePath(name)}/restore`;
export const restorePath = `${backupsPath}/restore`;

const kinds: Record<string, { label: string; tone: Tone }> = {
  scheduled: { label: 'Scheduled', tone: 'info' },
  manual: { label: 'Manual', tone: 'neutral' },
  'pre-restore': { label: 'Before restore', tone: 'warn' },
  'pre-migration': { label: 'Before migration', tone: 'neutral' },
};
export const kindLabel = (kind: string) => kinds[kind]?.label || kind;
export const kindTone = (kind: string): Tone => kinds[kind]?.tone || 'neutral';

/** The list comes newest first. */
export const isNewest = (archives: BackupArchive[], a: BackupArchive) => archives[0]?.name === a.name;

const plural = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`;
const every = (n: number, one: string) => (n === 1 ? `Every ${one}` : `Every ${plural(n, one)}`);

/** "Every week", "Every 3 days", "Every 12 hours": the largest whole unit. */
export function intervalText(seconds: number): string {
  for (const [unit, size] of [['week', 604_800], ['day', 86_400], ['hour', 3_600]] as const) {
    if (seconds % size === 0) return every(seconds / size, unit);
  }
  return every(Math.round(seconds / 60), 'minute');
}

export const scheduleText = (s: BackupSchedule): string =>
  s.enabled ? `${intervalText(s.intervalSeconds)} · keeps ${plural(s.keep, 'scheduled backup')}` : `Scheduled backups are off; set ${s.intervalKey} to turn them on.`;

/** "in 6 days", "in 5 hours", "within the hour". */
function runsIn(at: string | undefined, now: Date): string {
  if (!at) return 'soon';
  const hours = Math.floor((Date.parse(at) - now.getTime()) / 3_600_000);
  if (hours >= 24) return `in ${plural(Math.floor(hours / 24), 'day')}`;
  return hours >= 1 ? `in ${plural(hours, 'hour')}` : 'within the hour';
}

/** The line under "No backups yet": when the first scheduled one runs, or how to write one now. */
export function emptyHint(s: BackupSchedule, now: Date): string {
  if (!s.enabled) return 'Back up now to write the first one.';
  return `The first scheduled one runs ${runsIn(s.nextRun, now)}.`;
}

export interface ConfirmText {
  title: string;
  consequences: string[];
  confirmLabel: string;
  undoable: boolean | string;
}

const confirmText = (title: string, confirmLabel: string, undoable: boolean | string, consequences: string[]): ConfirmText => ({
  title,
  consequences,
  confirmLabel,
  undoable,
});

const secretsWarning = 'The archive holds the secret key, so anyone with the file can read every password and API key lootarr stores.';
const newestWarning = 'This is your newest backup; the next one is the most recent copy of your data.';

export const downloadConfirm = (a: BackupArchive) =>
  confirmText(`Download ${a.name}?`, 'Download', true, [secretsWarning, 'Keep the copy as safe as the data folder.']);

export const deleteConfirm = (a: BackupArchive, newest: boolean) =>
  confirmText(`Delete ${a.name}?`, 'Delete backup', false, ['The archive file is removed from the backups folder.', ...(newest ? [newestWarning] : [])]);

export const restoreConfirm = (a: BackupArchive) =>
  confirmText(`Restore ${a.name} on next start?`, 'Restore on next start', 'Cancel the restore any time before the restart.', [
    'lootarr keeps the current data as a Before restore backup.',
    'The restore runs the next time lootarr starts; restart it to apply.',
  ]);

/** Download, restore and delete; a database copy cannot be restored and the pending restore's archive stays. */
export const archiveActions = (a: BackupArchive): ActionItem[] => [
  { id: 'download', label: 'Download', icon: 'arrow-down' },
  { id: 'restore', label: 'Restore on next start', icon: 'refresh', disabled: !a.restorable || a.pendingRestore },
  { id: 'delete', label: 'Delete', icon: 'trash', danger: true, disabled: a.pendingRestore },
];

function writtenText(c: CommandState): string {
  const r = c.result;
  return r?.file ? `Backup written: ${r.file} (${formatBytes(r.sizeBytes || 0)})` : 'Backup written';
}

/** One line for a backup command: progress while it runs, the archive or the reason after. */
export function progressText(c: CommandState): string {
  if (c.state === 'completed') return writtenText(c);
  if (c.state === 'failed') return c.message ? `The backup failed: ${c.message}` : 'The backup failed';
  return `${c.message || 'Backing up'} · ${c.progress}%`;
}

/** A refused download: local network trust is not enough for a file holding every secret. */
export const downloadErrorText = (e: ApiError) =>
  e.status === 403 ? 'Sign in with your password or use the API key to download a backup.' : e.message;

export interface RestoreNote {
  tone: Tone;
  title: string;
  text: string;
  /** The restore can still be cancelled. */
  cancel: boolean;
}

const restoredTitle = (r: RestoreRecord) =>
  `Restored from ${r.archive}${r.finishedAt ? ` at ${formatAbsolute(new Date(r.finishedAt))}` : ''}`;

const waiting = (r: RestoreRecord, cancel: boolean): RestoreNote =>
  ({ tone: 'info', title: 'Restore pending: restart lootarr to apply', text: `lootarr restores ${r.archive} the next time it starts.`, cancel });

const notes: Record<RestoreRecord['state'], (r: RestoreRecord) => RestoreNote> = {
  pending: (r) => waiting(r, true),
  applying: (r) => waiting(r, false),
  failed: (r) => ({ tone: 'error', title: `Restore of ${r.archive} failed`, text: `${r.error ? `${r.error}. ` : ''}lootarr kept the current data.`, cancel: false }),
  done: (r) => ({ tone: 'ok', title: restoredTitle(r), text: '', cancel: false }),
};

/** The banner for the restore record, if there is one. */
export const restoreNote = (r: RestoreRecord | undefined): RestoreNote | undefined => (r ? notes[r.state](r) : undefined);

/** About's "Last restore" rows: present once a restore was applied. */
export function restoredItems(r: RestoreRecord | undefined): Property[] {
  if (r?.state !== 'done') return [];
  const items: Property[] = [{ key: 'restored', label: 'Last restore', value: restoredTitle(r) }];
  if (r.beforeArchive) items.push({ key: 'before', label: 'Data before it', value: r.beforeArchive, mono: true });
  return items;
}
