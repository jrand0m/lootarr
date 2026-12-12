// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect } from 'vitest';
import type { RecycledFile, RecycleSummary } from './api/types';
import { expiryText, itemLabel, purgeConfirm, purgeSummary, reasonLabel, recycleActions, restoreToast, summaryLine, fileName, keptBanner } from './recycle';

const now = new Date('2026-11-22T14:05:00Z');
const row = (o: Partial<RecycledFile> = {}): RecycledFile => ({
  id: 41, originalPath: '/media/movies/Dockside (2026)/Dockside (2026) WEBDL-720p.mkv', recyclePath: '/media/.lootarr-recycle/41/x.mkv',
  items: [{ ref: { kind: 'movie', id: 12 }, title: 'Dockside' }], kind: 'movie', reason: 'upgrade-replaced', size: 1_610_000_000,
  recycledAt: '2026-11-20T10:00:00Z', expiresAt: null, kept: true, availability: 'available', restorable: true, occupied: false, ...o,
});
const summary = (o: Partial<RecycleSummary> = {}): RecycleSummary => ({ count: 12, size: 45_000_000_000, purgeMode: 'dry-run', keepDays: 7, ...o });

describe('recycle helpers', () => {
  it('labels reasons from the status vocabulary', () => {
    expect(reasonLabel('upgrade-replaced')).toBe('Replaced by an upgrade');
    expect(reasonLabel('item-deleted')).toBe('Item deleted');
    expect(reasonLabel('something-new' as never)).toBe('something-new');
  });

  it('says why a file is kept, or when it goes', () => {
    expect(expiryText(row(), summary(), now)).toBe('Kept (purge is in dry-run)');
    expect(expiryText(row(), summary({ purgeMode: 'off' }), now)).toBe('Kept (purge is off)');
    expect(expiryText(row({ kept: false, expiresAt: '2026-11-25T14:05:00Z' }), summary({ purgeMode: 'live' }), now)).toBe('in 3 days');
    expect(expiryText(row({ kept: false, expiresAt: '2026-11-22T19:05:00Z' }), summary({ purgeMode: 'live' }), now)).toBe('in 5 hours');
    expect(expiryText(row({ kept: false, expiresAt: '2026-11-22T14:35:00Z' }), summary({ purgeMode: 'live' }), now)).toBe('now');
  });

  it('sums the area up in one line', () => {
    expect(summaryLine(summary())).toBe('12 files · 45.0 GB');
    expect(summaryLine(summary({ count: 1, size: 1_600_000_000 }))).toBe('1 file · 1.6 GB');
    expect(summaryLine(summary({ count: 0, size: 0 }))).toBeUndefined();
    expect(summaryLine(undefined)).toBeUndefined();
  });

  it('explains the kept state in a banner only while the purge waits', () => {
    expect(keptBanner(summary())).toMatch(/dry-run/);
    expect(keptBanner(summary({ purgeMode: 'off' }))).toMatch(/purge is off/);
    expect(keptBanner(summary({ purgeMode: 'live' }))).toBeUndefined();
    expect(keptBanner(undefined)).toBeUndefined();
  });

  it('names the items or says the item is gone', () => {
    expect(itemLabel(row())).toBe('Dockside');
    expect(itemLabel(row({ items: [{ ref: { kind: 'tv', id: 1 }, title: 'S01E01' }, { ref: { kind: 'tv', id: 2 }, title: 'S01E02' }] }))).toBe('S01E01, S01E02');
    expect(itemLabel(row({ items: null }))).toBe('Item deleted');
    expect(fileName('/a/b/Dockside.mkv')).toBe('Dockside.mkv');
    expect(fileName('C:\\a\\b.mkv')).toBe('b.mkv');
  });

  it('enables restore only when the file can go back, purge unless its root is unreachable', () => {
    const [restore, purge] = recycleActions(row());
    expect(restore).toMatchObject({ id: 'restore', disabled: false });
    expect(purge).toMatchObject({ id: 'purge', danger: true, disabled: false });
    expect(recycleActions(row({ restorable: false }))[0].disabled).toBe(true);
    expect(recycleActions(row({ availability: 'unavailable', restorable: false }))[1].disabled).toBe(true);
    expect(recycleActions(row({ availability: 'gone', restorable: false }))[1].disabled).toBe(false);
  });

  it('tells what a restore did and offers undo only when it replaced a file', () => {
    const plain = restoreToast({ id: 41, path: '/m/D/Dockside 720p.mkv', items: [{ ref: { kind: 'movie', id: 12 }, title: 'Dockside' }], relinked: true });
    expect(plain).toEqual({ message: 'Restored Dockside 720p.mkv', detail: 'It is the current file of Dockside again.', undo: undefined });
    const swapped = restoreToast({ id: 41, path: '/m/D/Dockside 720p.mkv', items: [{ ref: { kind: 'movie', id: 12 }, title: 'Dockside' }], relinked: true,
      replaced: '/m/D/Dockside 1080p.mkv', replacedAction: 77 });
    expect(swapped.detail).toBe('It is the current file of Dockside again. Dockside 1080p.mkv moved to the recycle area.');
    expect(swapped.undo).toBe(77);
    const orphan = restoreToast({ id: 41, path: '/m/D/Dockside 720p.mkv', items: null, relinked: false });
    expect(orphan.detail).toBe('Its item is gone, so it is listed under Unmapped files.');
  });

  it('states count and size before a purge and sums up the results', () => {
    expect(purgeConfirm([row({ size: 1_100_000_000 }), row({ id: 42, size: 2_000_000_000 })])).toBe('Purge 2 files (3.1 GB)? This cannot be undone.');
    expect(purgeConfirm([row()])).toBe('Purge 1 file (1.6 GB)? This cannot be undone.');
    expect(purgeSummary([{ id: 1, outcome: 'purged', size: 1 }, { id: 2, outcome: 'purged', size: 1 }, { id: 3, outcome: 'already-gone', size: 0 }]))
      .toEqual({ message: 'Purged 3 files', detail: '1 was already gone.', tone: 'ok' });
    expect(purgeSummary([{ id: 1, outcome: 'purged', size: 1 }, { id: 2, outcome: 'failed', size: 0, message: 'busy' }, { id: 3, outcome: 'unavailable', size: 0 }]))
      .toEqual({ message: 'Purged 1 file', detail: '2 stayed: busy; root folder unavailable.', tone: 'warn' });
    expect(purgeSummary([{ id: 2, outcome: 'kind-inactive', size: 0 }])).toEqual({ message: 'Purged 0 files', detail: '1 stayed: its media kind is not active.', tone: 'error' });
  });
  it('reads edges: blank labels and names fall back, boundaries round the right way', () => {
    expect(fileName('/a/b/')).toBe('/a/b/');
    expect(expiryText(row({ kept: true, expiresAt: '2026-11-25T14:05:00Z' }), summary({ purgeMode: 'live' }), now)).toBe('Kept (purge is off)');
    expect(expiryText(row(), undefined, now)).toBe('Kept (purge is off)');
    const live = (at: string) => expiryText(row({ kept: false, expiresAt: at }), summary({ purgeMode: 'live' }), now);
    expect(live('2026-11-22T15:05:00Z')).toBe('in 1 hour');
    expect(live('2026-11-23T14:05:00Z')).toBe('tomorrow');
    expect(restoreToast({ id: 41, path: '/m/a.mkv', items: null, relinked: true }).detail).toBe('It is the current file of its item again.');
    expect(purgeConfirm([row({ size: 0 })])).toBe('Purge 1 file (0 B)? This cannot be undone.');
  });
});
