// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect } from 'vitest';
import { render } from '@testing-library/svelte';
import RemovalNote, { removalParts, removalText } from './RemovalNote.svelte';

const now = new Date('2026-11-22T14:05:00Z');
/** What a reader hears, in order: the badge, each part and the time, joined the way the separators show. */
const text = (c: HTMLElement) => [c.querySelector('.rn > :first-child')?.textContent?.trim(), ...[...c.querySelectorAll('.part, time')].map((e) => e.textContent?.trim())].join(' | ');

describe('RemovalNote', () => {
  it('reads as one line: removed, client, reason, files kept and deleted, who and when', () => {
    const { container } = render(RemovalNote, { at: '2026-11-22T13:05:00Z', client: 'qbittorrent', reason: 'imported and stopped', by: 'automation', filesKept: 3, filesRemoved: 2, now });
    expect(text(container)).toBe('Removed | from qbittorrent | imported and stopped | 3 files kept (library) | 2 files deleted | by automation | 1h ago');
    expect(container.querySelector('time')?.getAttribute('datetime')).toBe('2026-11-22T13:05:00.000Z');
  });

  it('leaves out what it does not know and counts one file in the singular', () => {
    const { container } = render(RemovalNote, { at: now, filesKept: 1, now });
    expect(text(container)).toBe('Removed | 1 file kept (library) | just now');
    expect(container.querySelectorAll('.sep')).toHaveLength(2);
  });

  it('keeps the separators out of the accessible text', () => {
    const { container } = render(RemovalNote, { at: now, client: 'q', reason: 'cleanup', now });
    expect(container.querySelectorAll('.sep')).toHaveLength(2);
    expect([...container.querySelectorAll('.sep')].every((s) => s.getAttribute('aria-hidden') === 'true')).toBe(true);
  });

  it('gives the same words as text for timelines', () => {
    expect(removalParts({ client: 'qbittorrent', reason: 'cleanup', filesRemoved: 4, by: 'you' })).toEqual(['from qbittorrent', 'cleanup', '4 files deleted', 'by you']);
    expect(removalText({ client: 'qbittorrent', reason: 'lootarr gave up on this download', filesRemoved: 4 })).toBe('Removed from qbittorrent · lootarr gave up on this download · 4 files deleted');
    expect(removalText({ reason: 'cleanup' })).toBe('Removed · cleanup');
    expect(removalText({})).toBe('Removed');
  });
});
