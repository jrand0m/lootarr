// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import Logs from './Logs.svelte';
import { appContextKey } from '../../context.svelte';
import { ApiError } from '../../api/client';
import type { LogsPage, ServerLogLine } from '../../logs';

class FakeSource {
  static all: FakeSource[] = [];
  readyState = 0;
  onopen: ((e: Event) => void) | null = null;
  onerror: ((e: Event) => void) | null = null;
  listeners = new Map<string, (e: MessageEvent) => void>();
  closed = false;
  constructor(public url: string) { FakeSource.all.push(this); }
  addEventListener(type: string, fn: (e: MessageEvent) => void) { this.listeners.set(type, fn); }
  close() { this.closed = true; this.readyState = 2; }
  open() { this.readyState = 1; this.onopen?.(new Event('open')); }
  fail() { this.readyState = 0; this.onerror?.(new Event('error')); }
  send(type: string, data: object) { this.listeners.get(type)?.(new MessageEvent(type, { data: JSON.stringify(data) })); }
}

const line = (seq: number, o: Partial<ServerLogLine> = {}): ServerLogLine =>
  ({ seq, at: '2026-12-08T03:15:00.123Z', level: 'info', module: 'queue', message: `line ${seq}`, ...o });
const page = (o: Partial<LogsPage> = {}): LogsPage =>
  ({ next: 3, dropped: 0, modules: ['queue'], file: { available: true, sizeBytes: 10 }, lines: [line(1), line(2), line(3, { level: 'warn' })], ...o });

let frames: (() => void)[] = [];
beforeEach(() => {
  FakeSource.all = [];
  frames = [];
  vi.stubGlobal('EventSource', FakeSource);
  vi.stubGlobal('requestAnimationFrame', (cb: () => void) => frames.push(cb));
  history.replaceState(null, '', '#/system/logs');
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

function mount(get: (path: string, q?: Record<string, unknown>) => Promise<unknown>) {
  const api = { get: vi.fn(get), url: (p: string) => `api/v1/${p}` };
  render(Logs, { context: new Map([[appContextKey, { api }]]) });
  return api;
}

describe('System › Logs', () => {
  it('shows the recent lines, links the log file and opens the live tail', async () => {
    mount(async () => page());
    expect(await screen.findByText('line 2')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Download log file' }).getAttribute('href')).toBe('api/v1/system/logs/file');
    await waitFor(() => expect(FakeSource.all).toHaveLength(1));
    expect(FakeSource.all[0].url).toBe('api/v1/system/logs/stream');
  });

  it('adds the lines of one frame together and catches up after a reconnect', async () => {
    const api = mount(async (_p, q) => (q?.since ? page({ lines: [line(6)], dropped: 2 }) : page()));
    await waitFor(() => expect(FakeSource.all).toHaveLength(1));
    const src = FakeSource.all[0];
    src.open();
    src.send('line', line(4));
    src.send('line', line(5));
    expect(screen.queryByText('line 4')).toBeNull();
    frames.splice(0).forEach((f) => f());
    expect(await screen.findByText('line 5')).toBeTruthy();
    src.fail();
    src.open();
    expect(api.get).toHaveBeenLastCalledWith('system/logs', { level: 'debug', since: 5 });
    expect(await screen.findByText('line 6')).toBeTruthy();
    expect(screen.getByText('2 earlier lines were dropped')).toBeTruthy();
  });

  it('reads the filters from the URL and writes changes back', async () => {
    history.replaceState(null, '', '#/system/logs?level=warn&module=queue');
    mount(async () => page());
    expect(await screen.findByText('line 3')).toBeTruthy();
    expect(screen.queryByText('line 1')).toBeNull();
    await fireEvent.change(screen.getByRole('combobox', { name: 'Lowest level shown' }), { target: { value: 'error' } });
    expect(location.hash).toBe('#/system/logs?level=error&module=queue');
  });

  it('hides the file link when there is no log file, and says when nothing was logged', async () => {
    mount(async () => page({ lines: [], next: 0, file: { available: false, sizeBytes: 0 } }));
    expect(await screen.findByText('No log lines yet')).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Download log file' })).toBeNull();
  });

  it('offers a retry when the log does not load', async () => {
    let fail = true;
    mount(async () => { if (fail) throw new ApiError(500, { code: 'internal', message: 'Something broke' }); return page(); });
    expect(await screen.findByText("Couldn't load the log")).toBeTruthy();
    fail = false;
    await fireEvent.click(screen.getByRole('button', { name: /Retry|Try again/ }));
    expect(await screen.findByText('line 2')).toBeTruthy();
  });

  it('closes the stream when the page is left and asks for nothing more', async () => {
    const api = mount(async () => page());
    await waitFor(() => expect(FakeSource.all).toHaveLength(1));
    const calls = api.get.mock.calls.length;
    cleanup();
    expect(FakeSource.all[0].closed).toBe(true);
    FakeSource.all[0].fail();
    FakeSource.all[0].open();
    expect(api.get.mock.calls.length).toBe(calls);
  });

  it('keeps the lines and says so while the stream is offline', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      mount(async () => page());
      await waitFor(() => expect(FakeSource.all).toHaveLength(1));
      FakeSource.all[0].open();
      FakeSource.all[0].fail();
      vi.advanceTimersByTime(20_000);
      expect(await screen.findByText(/Live updates resume once lootarr answers again/)).toBeTruthy();
      expect(screen.getByText('line 2')).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });
});
