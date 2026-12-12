// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent } from '@testing-library/svelte';
import UntrackedDownloads from './UntrackedDownloads.svelte';
import { manyUntracked, untrackedItems } from '../../../storybook/assign-fixtures';

describe('UntrackedDownloads', () => {
  it('lists each download with why it is stuck and hands it to Assign', async () => {
    const onassign = vi.fn();
    const q = render(UntrackedDownloads, { items: untrackedItems, open: true, onassign });
    expect(q.getByText('4 downloads in your download client that nothing imports')).toBeTruthy();
    expect(q.getByText('qbit · movies')).toBeTruthy();
    expect(q.getByText('Added outside lootarr in the “isos” category; lootarr does not track it')).toBeTruthy();
    expect(q.getByText(/seeding/)).toBeTruthy();
    expect(q.getByText(/62%/)).toBeTruthy();
    await fireEvent.click(q.getByRole('button', { name: `Assign ${untrackedItems[1].name}` }));
    expect(onassign).toHaveBeenCalledWith(untrackedItems[1]);
    expect(q.queryByRole('textbox')).toBeNull();
  });

  it('pages and filters a long list', async () => {
    const q = render(UntrackedDownloads, { items: manyUntracked, open: true, pageSize: 20 });
    expect(q.getAllByRole('listitem')).toHaveLength(20);
    await fireEvent.click(q.getByRole('button', { name: 'Show 20 more' }));
    expect(q.getAllByRole('listitem')).toHaveLength(40);
    await fireEvent.click(q.getByRole('button', { name: 'Show 7 more' }));
    expect(q.getAllByRole('listitem')).toHaveLength(47);
    expect(q.queryByRole('button', { name: /more/ })).toBeNull();
    const box = q.getByRole('searchbox', { name: 'Filter untracked downloads' });
    await fireEvent.input(box, { target: { value: 'S01E' } });
    expect(q.getAllByRole('listitem').length).toBe(6);
    await fireEvent.input(box, { target: { value: 'MUSIC' } });
    expect(q.getAllByRole('listitem').length).toBe(15);
    await fireEvent.input(box, { target: { value: 'nothing here' } });
    expect(q.getByText('Nothing matches “nothing here”.')).toBeTruthy();
  });

  it('names unreachable clients, offers no Assign without a handler, and hides when empty', () => {
    const q = render(UntrackedDownloads, { items: untrackedItems.slice(0, 1), unreachable: ['box'], open: true });
    expect(q.getByText('Could not list box.')).toBeTruthy();
    expect(q.getByText('1 download in your download client that nothing imports')).toBeTruthy();
    expect(q.queryByRole('button', { name: /Assign/ })).toBeNull();
    const empty = render(UntrackedDownloads, { items: [] });
    expect(empty.container.querySelector('section')).toBeNull();
  });
});
