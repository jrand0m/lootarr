// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Library › Recycle area: pure helpers for its rows, banner, confirms and toasts.
import type { ActionItem } from '../lib/components/molecules/ActionMenu/ActionMenu.svelte';
import { formatBytes } from '../lib/format/quantity';
import { lookupStatus } from '../lib/status/vocabulary';
import type { PurgeOutcome, PurgeResult, RecycledFile, RecycleReason, RecycleSummary, RestoreResult } from './api/types';

const files = (n: number) => `${n} ${n === 1 ? 'file' : 'files'}`;

export const reasonLabel = (r: RecycleReason): string => lookupStatus('recycleReason', r)?.label || r;

/** The last part of a path, for either separator. */
export const fileName = (path: string): string => path.split(/[\\/]/).pop() || path;

/** "Kept (purge is in dry-run)", "Kept (purge is off)" or when the purge takes it: "in 3 days". */
export function expiryText(row: RecycledFile, summary: RecycleSummary | undefined, now: Date): string {
  if (row.kept || !row.expiresAt) return summary?.purgeMode === 'dry-run' ? 'Kept (purge is in dry-run)' : 'Kept (purge is off)';
  return untilText(new Date(row.expiresAt).getTime() - now.getTime());
}

const rtf = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });
const HOUR = 3_600_000;
/** "in 3 days", "in 5 hours", "now" once due. */
function untilText(ms: number): string {
  if (ms < HOUR) return 'now';
  return ms < 24 * HOUR ? rtf.format(Math.round(ms / HOUR), 'hour') : rtf.format(Math.round(ms / (24 * HOUR)), 'day');
}

/** "12 files · 45.0 GB"; nothing for an empty area. */
export function summaryLine(s: RecycleSummary | undefined): string | undefined {
  return s?.count ? `${files(s.count)} · ${formatBytes(s.size)}` : undefined;
}

/** Why files stay while the automatic purge waits; nothing while it runs. */
export function keptBanner(s: RecycleSummary | undefined): string | undefined {
  if (s?.purgeMode === 'dry-run') return `The automatic purge is in dry-run: it records what it would delete after ${s.keepDays} days and keeps every file here until you purge it.`;
  if (s?.purgeMode === 'off') return 'The automatic purge is off: every file stays here until you purge it.';
  return undefined;
}

export const itemLabel = (row: RecycledFile): string => (row.items?.length ? row.items.map((i) => i.title).join(', ') : 'Item deleted');

/** Restore needs the file and its place; purge needs a reachable root folder. */
export function recycleActions(row: RecycledFile): ActionItem[] {
  return [
    { id: 'restore', label: 'Restore', icon: 'undo', disabled: !row.restorable },
    { id: 'purge', label: 'Purge', icon: 'trash', danger: true, disabled: row.availability === 'unavailable' },
  ];
}

/** The toast after a restore; `undo` is the recycle entry of the file it replaced. */
export function restoreToast(res: RestoreResult): { message: string; detail: string; undo: number | undefined } {
  const names = res.items?.map((i) => i.title).join(', ');
  let detail = !res.relinked ? 'Its item is gone, so it is listed under Unmapped files.' : `It is the current file of ${names || 'its item'} again.`;
  if (res.replaced) detail += ` ${fileName(res.replaced)} moved to the recycle area.`;
  return { message: `Restored ${fileName(res.path)}`, detail, undo: res.replaced ? res.replacedAction : undefined };
}

export function purgeConfirm(rows: RecycledFile[]): string {
  const size = rows.reduce((n, r) => n + r.size, 0);
  return `Purge ${files(rows.length)} (${formatBytes(size)})? This cannot be undone.`;
}

const stayed: Record<Exclude<PurgeOutcome, 'purged' | 'already-gone'>, string> = {
  unavailable: 'root folder unavailable', 'kind-inactive': 'its media kind is not active', 'not-found': 'no longer in the recycle area', failed: 'could not delete',
};

/** One toast for a purge: purged and already-gone files count as purged; the rest stayed, with why. */
export function purgeSummary(results: PurgeResult[]): { message: string; detail?: string; tone: 'ok' | 'warn' | 'error' } {
  const done = results.filter((r) => r.outcome === 'purged' || r.outcome === 'already-gone');
  const gone = done.filter((r) => r.outcome === 'already-gone').length;
  const left = results.filter((r) => !done.includes(r));
  const message = `Purged ${files(done.length)}`;
  if (left.length) {
    const why = [...new Set(left.map((r) => r.message || stayed[r.outcome as keyof typeof stayed]))].join('; ');
    return { message, detail: `${left.length} stayed: ${why}.`, tone: done.length ? 'warn' : 'error' };
  }
  return { message, detail: gone ? `${gone} ${gone === 1 ? 'was' : 'were'} already gone.` : undefined, tone: 'ok' };
}
