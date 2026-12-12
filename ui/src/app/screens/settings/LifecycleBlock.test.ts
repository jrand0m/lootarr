// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/svelte';
import LifecycleBlock from './LifecycleBlock.svelte';
import { downloaderLifecycle } from '../../../lib/storybook/integration-fixtures';

describe('LifecycleBlock', () => {
  it('lists the client lifecycle settings in effect under its own heading', () => {
    render(LifecycleBlock, { props: { name: 'Harbour box', loaded: true, lifecycle: downloaderLifecycle } });
    expect(screen.getByRole('heading', { level: 2, name: 'Torrent lifecycle' })).toBeTruthy();
    const list = screen.getByLabelText('Torrent lifecycle of Harbour box');
    expect(list.textContent).toContain('Supported');
    expect(list.textContent).toContain('Remove finished torrents');
    expect(list.textContent).toContain('lan, lootarr-share');
  });

  it('says so when the client cannot report its torrents', () => {
    render(LifecycleBlock, { props: { name: 'Dockside usenet', loaded: true, lifecycle: null } });
    expect(screen.getByLabelText('Torrent lifecycle of Dockside usenet').textContent).toContain('Not supported');
  });

  it('shows a read error with a retry, and a placeholder while loading', async () => {
    const onretry = vi.fn();
    const { unmount } = render(LifecycleBlock, { props: { name: 'Harbour box', loaded: false, error: { message: 'timeout', label: 'Network' }, onretry } });
    expect(screen.getByRole('heading', { level: 3, name: "Couldn't read the client's torrent lifecycle" })).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: /retry/i }));
    expect(onretry).toHaveBeenCalledOnce();
    unmount();
    render(LifecycleBlock, { props: { name: 'Harbour box', loaded: false } });
    expect(screen.queryByLabelText('Torrent lifecycle of Harbour box')).toBeNull();
    expect(screen.getByRole('heading', { level: 2, name: 'Torrent lifecycle' })).toBeTruthy();
  });
});
