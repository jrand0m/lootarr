// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import Metadata from './Metadata.svelte';
import { appContextKey } from '../../context.svelte';
import { integrationManifests, integrationFailed, rowsOf } from '../../../lib/storybook/integration-fixtures';

function mount(key?: string) {
  const api = {
    list: vi.fn(async (path: string, _query?: unknown) => (path === 'integrations' ? rowsOf('metadata') : integrationManifests)),
    post: vi.fn(async () => integrationFailed), put: vi.fn(async () => undefined), del: vi.fn(), get: vi.fn(),
  };
  const navigate = vi.fn();
  const live = { on: () => () => {}, onreconnect: () => () => {} };
  render(Metadata, { props: { params: key ? { key } : {} }, context: new Map([[appContextKey, { api, live, navigate }]]) });
  return { api, navigate };
}

describe('Metadata screen', () => {
  it('lists the providers and opens one by its address', async () => {
    const { api, navigate } = mount();
    await screen.findAllByText('MusicBrainz mirror');
    expect(api.list.mock.calls.find((c) => c[0] === 'integrations')![1]).toEqual({ section: 'metadata' });
    await fireEvent.click(screen.getAllByRole('button', { name: 'TMDB' })[0]);
    expect(navigate).toHaveBeenCalledWith('/settings/metadata/tmdb');
  });

  it('shows a provider from the config file locked in the drawer', async () => {
    mount('tmdb');
    const drawer = await screen.findByRole('dialog', { name: /TMDB/ });
    expect(within(drawer).getByText('Managed by config')).toBeTruthy();
    expect(within(drawer).queryByRole('button', { name: 'Edit' })).toBeNull();
  });

  it('tests and edits a provider added here', async () => {
    const { api } = mount('mb');
    const drawer = await screen.findByRole('dialog', { name: /MusicBrainz mirror/ });
    await fireEvent.click(within(drawer).getByRole('button', { name: 'Test' }));
    await waitFor(() => expect(api.post).toHaveBeenCalledWith('integrations/metadata/mb/test'));
    expect((await within(drawer).findAllByText(/the client refused the password/)).length).toBeGreaterThan(0);
    await fireEvent.click(within(drawer).getByRole('button', { name: 'Edit' }));
    await waitFor(() => expect(screen.getAllByRole('dialog', { name: 'MusicBrainz mirror' }).length).toBe(2));
    expect(screen.getByRole('button', { name: 'Test and save' })).toBeTruthy();
  });
});
