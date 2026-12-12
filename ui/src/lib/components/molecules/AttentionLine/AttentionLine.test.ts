// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent } from '@testing-library/svelte';
import AttentionLine from './AttentionLine.svelte';

const unlinked = { reason: 'unlinked' as const, message: 'Not linked to a library item: lootarr cannot import it', assignable: true };
const shadow = { reason: 'kind-off' as const, message: 'Movies are in shadow mode', assignable: false };

describe('AttentionLine', () => {
  it('says why and offers Assign when it helps', async () => {
    const onassign = vi.fn();
    const { getByText, getByRole, container } = render(AttentionLine, { attention: unlinked, title: 'Dockside', onassign });
    expect(getByText(unlinked.message)).toBeTruthy();
    expect(container.querySelector('.warn')).toBeTruthy();
    await fireEvent.click(getByRole('button', { name: 'Assign Dockside' }));
    expect(onassign).toHaveBeenCalledOnce();
  });

  it('has no button when assigning cannot help or nobody listens, and reads a kind off as information', () => {
    const off = render(AttentionLine, { attention: shadow, title: 'Dockside', onassign: () => {} });
    expect(off.queryByRole('button')).toBeNull();
    expect(off.container.querySelector('.info')).toBeTruthy();
    off.unmount();
    const ro = render(AttentionLine, { attention: unlinked, title: 'Dockside' });
    expect(ro.queryByRole('button')).toBeNull();
  });

  it('keeps the full text in the tooltip when compact', () => {
    const { container, rerender } = render(AttentionLine, { attention: unlinked, title: 'x', compact: true });
    expect(container.querySelector('.msg')!.getAttribute('title')).toBe(unlinked.message);
    void rerender({ attention: unlinked, title: 'x', compact: false });
  });
});
