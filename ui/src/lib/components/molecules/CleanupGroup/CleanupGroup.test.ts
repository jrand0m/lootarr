// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent } from '@testing-library/svelte';
import CleanupGroup from './CleanupGroup.svelte';

const base = { title: 'Imported and finished', description: 'lootarr imported these.', count: 540, size: 1.9e12, removable: 538, removableSize: 1.88e12, kept: 2 };

describe('CleanupGroup', () => {
  it('shows the group, its counts and sizes, and the removable share', () => {
    const { getByRole, container } = render(CleanupGroup, base);
    expect(getByRole('heading', { level: 3, name: 'Imported and finished' })).toBeTruthy();
    expect(getByRole('region', { name: 'Imported and finished' })).toBeTruthy();
    const dds = [...container.querySelectorAll('dd')].map((d) => d.textContent?.replace(/\s+/g, ' ').trim());
    expect(dds).toEqual(['540 torrents·1.9 TB', '538 torrents·1.9 TB', '2 torrents']);
    const meter = getByRole('meter', { name: 'Removable in Imported and finished' });
    expect(meter.getAttribute('aria-valuenow')).toBe('538');
    expect(meter.getAttribute('aria-valuemax')).toBe('540');
    expect(meter.getAttribute('aria-valuetext')).toBe('538 of 540 removable');
  });

  it('counts one torrent in the singular and keeps the meter defined for an empty group', () => {
    const { container, getByRole } = render(CleanupGroup, { ...base, count: 0, size: 0, removable: 0, removableSize: 0, kept: 1 });
    expect(container.querySelectorAll('dd')[2].textContent?.replace(/\s+/g, ' ').trim()).toBe('1 torrent');
    expect(getByRole('meter').getAttribute('aria-valuemax')).toBe('1');
  });

  it('reviews and removes through the callbacks, Review first in the tab order', async () => {
    const onreview = vi.fn();
    const onconfirm = vi.fn();
    const { getAllByRole } = render(CleanupGroup, { ...base, onreview, onconfirm });
    const [review, remove] = getAllByRole('button');
    expect(review.textContent?.trim()).toBe('Review');
    expect(remove.textContent?.trim()).toBe('Remove 538');
    await fireEvent.click(review);
    await fireEvent.click(remove);
    expect(onreview).toHaveBeenCalledOnce();
    expect(onconfirm).toHaveBeenCalledOnce();
  });

  it('turns Remove off when nothing is removable, and only then', () => {
    const none = render(CleanupGroup, { ...base, removable: 0, removableSize: 0, kept: 540 });
    expect((none.getByRole('button', { name: 'Remove 0' }) as HTMLButtonElement).disabled).toBe(true);
    expect((none.getByRole('button', { name: 'Review' }) as HTMLButtonElement).disabled).toBe(false);
    none.unmount();
    const one = render(CleanupGroup, { ...base, removable: 1 });
    expect((one.getByRole('button', { name: 'Remove 1' }) as HTMLButtonElement).disabled).toBe(false);
  });

  it('says how many are still being checked, only when some are', () => {
    const { container, rerender } = render(CleanupGroup, { ...base, checking: 12 });
    expect(container.textContent).toContain('12 still being checked; they stay until the check ends.');
    rerender({ ...base, checking: 0 });
    expect(container.textContent).not.toContain('still being checked');
  });

  it('shows the removal running and an error as an alert', () => {
    const { getByRole, container } = render(CleanupGroup, { ...base, busy: true, error: 'qbittorrent is not answering' });
    const remove = getByRole('button', { name: /Remove 538/ });
    expect(remove.getAttribute('aria-busy')).toBe('true');
    expect(container.querySelector('section')?.getAttribute('aria-busy')).toBe('true');
    expect(getByRole('alert').textContent).toBe('qbittorrent is not answering');
  });

  it('takes the heading level of the page outline', () => {
    const { getByRole } = render(CleanupGroup, { ...base, level: 2 });
    expect(getByRole('heading', { level: 2 })).toBeTruthy();
  });
});
