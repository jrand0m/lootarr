// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import Health from './Health.svelte';
import { appContextKey } from '../../context.svelte';
import type { IntegrationHealth } from '../../api/types';

const failing = (type: string, key: string): IntegrationHealth => ({
  ref: { type, key }, status: 'failing', since: '2026-12-08T09:00:00Z', consecutiveFailures: 3, lastErrorMessage: 'did not answer',
});

describe('Health screen', () => {
  it('opens the settings page of the failing download client, connection or provider', async () => {
    const rows = [failing('downloader', 'harbourbox'), failing('notifier', 'phone'), failing('metadata', 'tmdb')];
    const api = { list: vi.fn(async () => rows), get: vi.fn(async () => ({ items: [] })), post: vi.fn(), del: vi.fn() };
    const live = { on: () => () => {}, onreconnect: () => () => {} };
    render(Health, { context: new Map([[appContextKey, { api, live, toasts: { push: vi.fn() } }]]) });
    const links = (await screen.findAllByRole('link', { name: 'Open settings' })).map((a) => a.getAttribute('href'));
    expect(links).toEqual(expect.arrayContaining([
      '#/settings/download-clients/harbourbox', '#/settings/connections/notifications.phone', '#/settings/metadata/tmdb',
    ]));
  });
});
