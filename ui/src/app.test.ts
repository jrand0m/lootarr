// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, waitFor } from '@testing-library/svelte';
import App from './App.svelte';

type Routes = Record<string, unknown>;

function serve(routes: Routes) {
  return vi.fn(async (input: RequestInfo | URL) => {
    const path = String(input).replace(/^api\/v1\//, '').split('?')[0];
    if (path in routes) {
      const body = routes[path];
      return typeof body === 'string' ? new Response(body, { status: 200 }) : new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
    }
    return new Response(JSON.stringify({ error: { code: 'not_found', message: 'no such endpoint' } }), { status: 404 });
  });
}

class StubEventSource {
  readyState = 0;
  onopen = null;
  onerror = null;
  addEventListener() {}
  close() {}
}

beforeEach(() => {
  vi.stubGlobal('EventSource', StubEventSource);
  location.hash = '';
});
afterEach(() => vi.unstubAllGlobals());

describe('App', () => {
  it('shows first run until the admin password is set', async () => {
    vi.stubGlobal('fetch', serve({ firstrun: { required: true, authMode: 'password' } }));
    const { findByRole } = render(App);
    expect((await findByRole('heading', { level: 1 })).textContent).toBe('Set up lootarr');
    expect(location.hash).toBe('#/setup');
  });

  it('sends a signed-out visitor to sign-in', async () => {
    vi.stubGlobal('fetch', serve({ firstrun: { required: false }, 'auth/me': { authenticated: false } }));
    const { findByRole } = render(App);
    expect((await findByRole('heading', { level: 1 })).textContent).toBe('Sign in to lootarr');
    expect(location.hash).toBe('#/login');
  });

  it('renders the shell and the dashboard when signed in', async () => {
    vi.stubGlobal('fetch', serve({
      firstrun: { required: false }, 'auth/me': { authenticated: true, method: 'session' },
      'system/status': { version: 'dev', enabledKinds: ['movie'], configSource: { kind: 'args' } },
      qualityprofiles: { items: [] }, 'health/integrations': { items: [] }, queue: { items: null }, movies: { items: [] },
      history: { items: [] }, 'wanted/missing': { items: [] }, 'config/export': 'LOOTARR_MEDIAKINDS_MOVIE_MODE=active\n',
    }));
    const { findByRole, getByRole } = render(App);
    await waitFor(() => expect(getByRole('navigation', { name: 'Main' })).toBeTruthy());
    expect((await findByRole('heading', { level: 1, name: 'Dashboard' }, { timeout: process.env.CI ? 20000 : 3000 })).textContent).toBe('Dashboard');
  });

  it('shows a calm error when the server does not answer', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('Failed to fetch'); }));
    const { findByText } = render(App);
    expect(await findByText("Couldn't reach lootarr")).toBeTruthy();
  });

  it('takes the owner from the setup screen to quality setup when a provider is offered', async () => {
    vi.stubGlobal('fetch', serve({
      firstrun: { required: true, authMode: 'password' }, 'auth/setup': {}, 'auth/apikey': { apiKey: 'k3y' },
      'onboarding/providers': { show: true, showOnEmpty: true, installed: [], catalogue: [] },
      'auth/me': { authenticated: true, method: 'session' }, 'system/status': { version: 'dev', enabledKinds: ['movie'], configSource: { kind: 'args' } },
      qualityprofiles: { items: [] }, 'health/integrations': { items: [] }, queue: { items: null }, 'config/export': '',
    }));
    const { findByRole, container } = render(App);
    await findByRole('heading', { level: 1, name: 'Set up lootarr' });
    const [pw, confirm] = [...container.querySelectorAll<HTMLInputElement>('input[autocomplete="new-password"]')];
    await fireEvent.input(pw, { target: { value: 'correct horse battery staple' } });
    await fireEvent.input(confirm, { target: { value: 'correct horse battery staple' } });
    await fireEvent.click(await findByRole('button', { name: 'Set password and continue' }));
    await fireEvent.click(await findByRole('button', { name: 'Set up quality for the devices you watch on' }));
    await waitFor(() => expect(location.hash).toBe('#/settings/profiles/setup'));
    // the setup screen loads and settles before the next test starts
    expect(await findByRole('heading', { level: 1, name: 'Set up quality for the devices you watch on?' }, { timeout: 5000 })).toBeTruthy();
    expect(location.hash).toBe('#/settings/profiles/setup');
  });

});
