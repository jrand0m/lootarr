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

// busy is the wait for the first screen: rendering the whole app on a loaded
// machine can take many seconds, and a find returns as soon as it matches.
const busy = { timeout: 20000 };

describe('App', { timeout: 60000 }, () => {
  it('shows first run until the admin password is set', async () => {
    vi.stubGlobal('fetch', serve({ firstrun: { required: true, authMode: 'password' } }));
    const { findByRole } = render(App);
    expect((await findByRole('heading', { level: 1 }, busy)).textContent).toBe('Set up lootarr');
    expect(location.hash).toBe('#/setup');
  });

  it('sends a signed-out visitor to sign-in', async () => {
    vi.stubGlobal('fetch', serve({ firstrun: { required: false }, 'auth/me': { authenticated: false } }));
    const { findByRole } = render(App);
    expect((await findByRole('heading', { level: 1 }, busy)).textContent).toBe('Sign in to lootarr');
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
    expect((await findByRole('heading', { level: 1, name: 'Dashboard' }, busy)).textContent).toBe('Dashboard');
  });

  it('shows a calm error when the server does not answer', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('Failed to fetch'); }));
    const { findByText } = render(App);
    expect(await findByText("Couldn't reach lootarr", {}, busy)).toBeTruthy();
  });

  it('takes the owner from the setup screen to quality setup when a provider is offered', async () => {
    vi.stubGlobal('fetch', serve({
      firstrun: { required: true, authMode: 'password' }, 'auth/setup': {}, 'auth/apikey': { apiKey: 'k3y' },
      'onboarding/providers': { show: true, showOnEmpty: true, installed: [], catalogue: [] },
      'auth/me': { authenticated: true, method: 'session' }, 'system/status': { version: 'dev', enabledKinds: ['movie'], configSource: { kind: 'args' } },
      qualityprofiles: { items: [] }, 'health/integrations': { items: [] }, queue: { items: null }, 'config/export': '',
    }));
    const { findByRole, container } = render(App);
    await findByRole('heading', { level: 1, name: 'Set up lootarr' }, busy);
    const [pw, confirm] = [...container.querySelectorAll<HTMLInputElement>('input[autocomplete="new-password"]')];
    await fireEvent.input(pw, { target: { value: 'correct horse battery staple' } });
    await fireEvent.input(confirm, { target: { value: 'correct horse battery staple' } });
    await fireEvent.click(await findByRole('button', { name: 'Set password and continue' }));
    await fireEvent.click(await findByRole('button', { name: 'Set up quality for the devices you watch on' }));
    await waitFor(() => expect(location.hash).toBe('#/settings/profiles/setup'));
    // the setup screen loads and settles before the next test starts
    expect(await findByRole('heading', { level: 1, name: 'Set up quality for the devices you watch on?' }, busy)).toBeTruthy();
    expect(location.hash).toBe('#/settings/profiles/setup');
  });

  it('assigns a stuck download from the queue', async () => {
    const stuck = { id: 41, downloader: 'qbit', downloadId: 'abc', protocol: 'torrent', kind: 'tv', grabId: 1, title: 'Harbour.Lights.S02.1080p.WEB-DL-GRP',
      state: 'import-blocked', links: [], progress: 1, size: 1, downloaded: 1, speed: 0, eta: 0, seeders: 0, peers: 0, category: 'tv-sonarr', held: false,
      addedAt: '2026-12-01T00:00:00Z', attention: { reason: 'unlinked', message: 'Not linked to a library item: lootarr cannot import it', assignable: true } };
    const units = [{ item: { kind: 'tv', id: 7201 }, season: 2, number: 1, label: 'S02E01', proposed: true }];
    const fetch = serve({
      firstrun: { required: false }, 'auth/me': { authenticated: true, method: 'session' },
      'system/status': { version: 'dev', enabledKinds: ['tv'], configSource: { kind: 'args' } },
      qualityprofiles: { items: [] }, 'health/integrations': { items: [] }, queue: { items: [stuck] }, 'queue/order': { items: [], clients: [] },
      jobs: { items: [] }, movies: { items: [] }, 'config/export': '',
      'queue/41/assign': { download: 41, title: stuck.title, downloader: 'qbit', category: 'tv-sonarr', attention: stuck.attention, kind: 'tv',
        kinds: [{ kind: 'movie', category: 'movies', mode: 'active' }, { kind: 'tv', category: 'tv', mode: 'active' }],
        parsed: { title: 'Harbour Lights', seasons: [2] },
        candidates: [{ item: { kind: 'tv', id: 7, variant: 'series' }, title: 'Harbour Lights', year: 2019, exact: true, links: [units[0].item], units }] },
      'queue/assign': { results: [{ id: 41, status: 'assigned', category: 'tv', links: [units[0].item], imported: true, message: 'Filed under “tv” and linked to 1 item; import started' }] },
    });
    vi.stubGlobal('fetch', fetch);
    location.hash = '#/activity/queue';
    const { findByText, findByRole, findAllByRole } = render(App);
    expect(await findByText('Not linked to a library item: lootarr cannot import it', {}, busy)).toBeTruthy();
    await fireEvent.click((await findAllByRole('button', { name: `Assign ${stuck.title}` }))[0]);
    expect(await findByRole('radio', { name: 'Harbour Lights' })).toBeTruthy();
    await fireEvent.click(await findByRole('button', { name: 'Assign' }));
    expect(await findByText(`Assigned ${stuck.title}`)).toBeTruthy();
    const post = (fetch.mock.calls as unknown as [string, RequestInit][]).find(([url]) => url.includes('queue/assign') && !url.includes('41'));
    expect(JSON.parse(String(post![1].body))).toEqual({ kind: 'tv', targets: [{ id: 41, items: [{ kind: 'tv', id: 7201 }] }], confirm: false });
  });

  it('adopts a download lootarr does not track from the queue', async () => {
    const stray = { client: 'qbit', id: 'A1', name: 'Dockside.2026.2160p.WEB-DL-GRP', category: 'movies', state: 'completed', progress: 1, size: 1, kind: 'movie',
      attention: { reason: 'untracked', assignable: true, message: 'Added outside lootarr: it sits in “movies”, but lootarr has no record of it, so nothing imports it' } };
    const options = { download: 0, title: stray.name, downloader: 'qbit', category: 'movies', attention: stray.attention, kind: 'movie',
      kinds: [{ kind: 'movie', category: 'movies', mode: 'active' }], parsed: { title: 'Dockside', year: 2026 },
      candidates: [{ item: { kind: 'movie', id: 12 }, title: 'Dockside', year: 2026, exact: true, links: [{ kind: 'movie', id: 12 }] }] };
    const routes = serve({
      firstrun: { required: false }, 'auth/me': { authenticated: true, method: 'session' },
      'system/status': { version: 'dev', enabledKinds: ['movie'], configSource: { kind: 'args' } },
      qualityprofiles: { items: [] }, 'health/integrations': { items: [] }, queue: { items: null }, 'queue/order': { items: [], clients: [] },
      jobs: { items: [] }, movies: { items: [] }, 'config/export': '', 'queue/untracked': { items: [stray] },
      'downloaders/qbit/torrents/A1/adopt': options,
    });
    const posts: [string, unknown][] = [];
    vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      if (init?.method === 'POST') {
        posts.push([String(input), JSON.parse(String(init.body))]);
        return new Response(JSON.stringify({ id: 77, status: 'assigned', category: 'movies', links: [{ kind: 'movie', id: 12 }],
          message: 'Filed under “movies” and linked to 1 item; lootarr tracks it now and imports it once it is complete' }), { status: 200, headers: { 'Content-Type': 'application/json' } });
      }
      return routes(input);
    }));
    location.hash = '#/activity/queue';
    const { findByText, findByRole, queryByRole } = render(App);
    await fireEvent.click(await findByText('Not tracked by lootarr', {}, busy));
    await fireEvent.click(await findByRole('button', { name: `Assign ${stray.name}` }));
    expect(await findByRole('radio', { name: 'Dockside' })).toBeTruthy();
    expect(queryByRole('radio', { name: 'Leave it unlinked' })).toBeNull();
    await fireEvent.click(await findByRole('button', { name: 'Assign' }));
    expect(await findByText(`Assigned ${stray.name}`)).toBeTruthy();
    expect(posts).toEqual([['api/v1/downloaders/qbit/torrents/A1/adopt', { kind: 'movie', items: [{ kind: 'movie', id: 12 }] }]]);
  });
});
