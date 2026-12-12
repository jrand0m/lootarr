// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent, waitFor } from '@testing-library/svelte';
import BulkAssignDialog from './BulkAssignDialog.svelte';
import { bulkApplied, bulkDownloads, bulkPreview, kinds } from '../../../storybook/assign-fixtures';

const base = { open: true, modal: false, downloads: bulkDownloads, kinds };

describe('BulkAssignDialog', () => {
  it('previews per download, assigns the planned ones and offers review for the rest', async () => {
    const onpreview = vi.fn().mockResolvedValue(bulkPreview);
    const onapply = vi.fn().mockResolvedValue(bulkApplied);
    const onreview = vi.fn();
    const q = render(BulkAssignDialog, { ...base, onpreview, onapply, onreview });
    await waitFor(() => expect(q.getByRole('list', { name: 'Preview' })).toBeTruthy());
    expect(onpreview).toHaveBeenCalledWith('movie');
    expect(q.getByText('2 library items match the release name; pick one')).toBeTruthy();
    const go = q.getByRole('button', { name: 'Assign 3' });
    await fireEvent.click(go);
    await waitFor(() => expect(q.getByRole('list', { name: 'Outcome' })).toBeTruthy());
    expect(onapply).toHaveBeenCalledWith('movie');
    expect(q.getByText('category: not supported by this client')).toBeTruthy();
    expect(q.queryByRole('button', { name: /^Assign/ })).toBeNull();
    expect(q.getByRole('button', { name: 'Done' })).toBeTruthy();
    await fireEvent.click(q.getByRole('button', { name: `Review ${bulkDownloads[2].title}` }));
    expect(onreview).toHaveBeenCalledWith(43);
  });

  it('previews again for another kind and refuses a kind that cannot be used', async () => {
    const onpreview = vi.fn().mockResolvedValue(bulkPreview);
    const q = render(BulkAssignDialog, { ...base, onpreview });
    await waitFor(() => expect(onpreview).toHaveBeenCalledTimes(1));
    await fireEvent.click(q.getByRole('radio', { name: 'TV' }));
    await waitFor(() => expect(onpreview).toHaveBeenLastCalledWith('tv'));
    expect(q.container.textContent).toContain('Files them under “tv”');
    await fireEvent.click(q.getByRole('radio', { name: 'Music' }));
    await waitFor(() => expect(q.container.textContent).toContain('Music in shadow mode: the change is only recorded'));
    const book = render(BulkAssignDialog, { ...base, kind: 'book', onpreview: vi.fn() });
    expect(book.getByText('Books cannot be imported yet')).toBeTruthy();
    expect((book.getByRole('button', { name: 'Assign 0' }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('shows errors inline', async () => {
    const q = render(BulkAssignDialog, { ...base, onpreview: vi.fn().mockRejectedValue(new Error('offline')) });
    await waitFor(() => expect(q.getByText("Couldn't preview")).toBeTruthy());
    expect(q.getByText('offline')).toBeTruthy();
    const r = render(BulkAssignDialog, { ...base, onpreview: vi.fn().mockResolvedValue(bulkPreview), onapply: vi.fn().mockRejectedValue('boom') });
    await waitFor(() => expect(r.getAllByRole('button', { name: 'Assign 3' })).toBeTruthy());
    await fireEvent.click(r.getAllByRole('button', { name: 'Assign 3' })[0]);
    await waitFor(() => expect(r.getByText('boom')).toBeTruthy());
  });

  it('shows the load', () => {
    const q = render(BulkAssignDialog, { ...base, onpreview: () => new Promise(() => {}) });
    expect(q.container.querySelector('[aria-busy="true"]')).toBeTruthy();
  });
});
