// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import Calendar from './Calendar.svelte';
import source from './Calendar.svelte?raw';
import { appContextKey } from '../../context.svelte';
import type { CalendarEntry } from '../../api/types';

const ep: CalendarEntry = {
  id: 'episode-9', kind: 'tv', item: { kind: 'tv', id: 9 }, parent: { id: 3, title: 'The Long Haul' }, title: 'The Long Haul',
  detail: 'S02E05 · Crossing', at: new Date(2026, 11, 9, 21).toISOString(), allDay: false, dateType: 'airs', status: 'wanted',
};
const mv: CalendarEntry = {
  id: 'movie-4-digital', kind: 'movie', item: { kind: 'movie', id: 4 }, title: 'Quay Lights', detail: '',
  at: '2026-12-10T00:00:00Z', allDay: true, dateType: 'digital', status: 'not_available',
};

function mount(o: { kinds?: string[]; entries?: CalendarEntry[]; fail?: boolean; connection?: string } = {}) {
  let items = o.entries ?? [ep, mv];
  const handlers = new Map<string, () => void>();
  let reconnect = () => {};
  const api = {
    get: vi.fn(async (path: string) => {
      if (path === 'auth/apikey/readonly') return { apiKey: 'ro-key' };
      if (o.fail) throw new Error('down');
      return { from: '', to: '', items };
    }),
  };
  const live = {
    connection: o.connection ?? 'live',
    on: (p: string, fn: () => void) => { handlers.set(p, fn); return () => {}; },
    onreconnect: (fn: () => void) => { reconnect = fn; return () => {}; },
  };
  const navigate = vi.fn();
  const status = { data: { enabledKinds: o.kinds ?? ['tv', 'movie', 'music'] }, load: vi.fn() };
  render(Calendar, { context: new Map([[appContextKey, { api, live, status, navigate, toasts: { push: vi.fn() } }]]) });
  return { api, navigate, handlers, reconnect: () => reconnect(), setItems: (e: CalendarEntry[]) => (items = e) };
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date(2026, 11, 9, 15, 30));
  history.replaceState(null, '', '#/wanted/calendar');
});
afterEach(() => vi.useRealTimers());

describe('Wanted › Calendar', () => {
  it('loads the calendar organism on demand, never statically', () => {
    const src = source as string;
    expect(src).not.toMatch(/import\s+\w+\s+from\s+['"][^'"]*Calendar\/Calendar\.svelte['"]/);
    expect(src).toContain('loadCalendar()');
  });

  it('asks for the shown window and shows episodes and all-day releases with their status', async () => {
    const { api } = mount();
    expect(await screen.findByRole('button', { name: /21:00, The Long Haul, S02E05 · Crossing, TV, Missing/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Quay Lights, Digital release, Movie, Not available yet' })).toBeTruthy();
    const [, q] = api.get.mock.calls.find(([p]) => p === 'calendar') as unknown as [string, { from: string; to: string }];
    expect(Date.parse(q.to) - Date.parse(q.from)).toBeGreaterThanOrEqual(7 * 86_400_000);
    expect(Date.parse(q.from)).toBeLessThanOrEqual(new Date(2026, 11, 7).getTime());
  });

  it('shows chips only for enabled kinds among TV and movies, and filters by them', async () => {
    mount();
    const group = await screen.findByRole('group', { name: 'Show kinds' });
    expect(within(group).getAllByRole('button').map((b) => b.textContent?.trim())).toEqual(['TV', 'Movies']);
    await fireEvent.click(within(group).getByRole('button', { name: /TV/ }));
    await waitFor(() => expect(screen.queryByRole('button', { name: /The Long Haul/ })).toBeNull());
    expect(location.hash).toContain('kinds=movie');
  });

  it('hides a disabled kind: no chip and no entries', async () => {
    mount({ kinds: ['tv'] });
    expect(await screen.findByRole('button', { name: /The Long Haul/ })).toBeTruthy();
    expect(screen.queryByRole('group', { name: 'Show kinds' })).toBeNull();
    expect(screen.queryByRole('button', { name: /Quay Lights/ })).toBeNull();
  });

  it('follows the view and period in the URL and steps with the keys', async () => {
    const { api } = mount();
    await screen.findByRole('button', { name: /The Long Haul/ });
    expect(location.hash).toContain('view=week');
    await fireEvent.keyDown(window, { key: 'ArrowRight' });
    await waitFor(() => expect(location.hash).toContain('from=2026-12-16'));
    await waitFor(() => expect(api.get.mock.calls.filter(([p]) => p === 'calendar').length).toBeGreaterThan(1));
    await fireEvent.keyDown(window, { key: 't' });
    await waitFor(() => expect(location.hash).toContain('from=2026-12-09'));
    await fireEvent.keyDown(window, { key: 'ArrowLeft', metaKey: true });
    expect(location.hash).toContain('from=2026-12-09');
  });

  it('opens a movie or the series of an episode', async () => {
    const { navigate } = mount();
    await fireEvent.click(await screen.findByRole('button', { name: /Quay Lights/ }));
    expect(navigate).toHaveBeenCalledWith('/library/movies/4');
    await fireEvent.click(screen.getByRole('button', { name: /The Long Haul/ }));
    expect(navigate).toHaveBeenCalledWith('/library/tv/3');
  });

  it('turns an entry Queued in place after a grab, and refetches on reconnect', async () => {
    const m = mount();
    await screen.findByRole('button', { name: /Missing/ });
    m.setItems([{ ...ep, status: 'queued' }, mv]);
    m.handlers.get('grab.sent')?.();
    expect(await screen.findByRole('button', { name: /The Long Haul, S02E05 · Crossing, TV, Queued/ }, { timeout: 2000 })).toBeTruthy();
    const before = m.api.get.mock.calls.length;
    m.reconnect();
    await waitFor(() => expect(m.api.get.mock.calls.length).toBeGreaterThan(before));
  });

  it('says the calendar may be out of date while offline', async () => {
    mount({ connection: 'offline' });
    expect(await screen.findByText('This may be out of date')).toBeTruthy();
  });

  it('shows an error with retry', async () => {
    mount({ fail: true });
    expect(await screen.findByText("Couldn't load the calendar")).toBeTruthy();
    expect(screen.getByRole('button', { name: /Retry|Try again/ })).toBeTruthy();
  });

  it('gives the feed address with the read-only key and how to end it', async () => {
    const { api } = mount();
    await fireEvent.click(await screen.findByRole('button', { name: 'Subscribe' }));
    const dialog = await screen.findByRole('dialog', { name: 'Subscribe to the calendar' });
    await waitFor(() => expect(api.get).toHaveBeenCalledWith('auth/apikey/readonly', undefined, expect.anything()));
    expect(await within(dialog).findByText(/anyone holding it can read this calendar/)).toBeTruthy();
    expect(within(dialog).getByText(/rotate or revoke that key/)).toBeTruthy();
    expect(within(dialog).getByLabelText('Calendar address, hidden')).toBeTruthy();
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Show Calendar address' }));
    expect(dialog.textContent).toContain('feed/calendar.ics?apikey=ro-key');
  });
});
