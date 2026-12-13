// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SourceLike } from './live.svelte';
import { LogTail, filtersFromParams, filtersToParams, logsQuery, toLogLine, type ServerLogLine } from './logs';

class FakeSource implements SourceLike {
  readyState = 0;
  onopen: ((e: Event) => void) | null = null;
  onerror: ((e: Event) => void) | null = null;
  listeners = new Map<string, (e: MessageEvent) => void>();
  closed = false;
  constructor(public url: string) {}
  addEventListener(type: string, fn: (e: MessageEvent) => void) { this.listeners.set(type, fn); }
  close() { this.closed = true; this.readyState = 2; }
  open() { this.readyState = 1; this.onopen?.(new Event('open')); }
  fail(closed = false) { this.readyState = closed ? 2 : 0; this.onerror?.(new Event('error')); }
  send(type: string, data: object) { this.listeners.get(type)?.(new MessageEvent(type, { data: JSON.stringify(data) })); }
}

const line = (seq: number, o: Partial<ServerLogLine> = {}): ServerLogLine =>
  ({ seq, at: '2026-12-08T03:15:00.123Z', level: 'info', module: 'queue', message: `line ${seq}`, fields: {}, ...o });

describe('log queries and URL filters', () => {
  it('asks for every level and only what is set', () => {
    expect(logsQuery()).toEqual({ level: 'debug' });
    expect(logsQuery(41)).toEqual({ level: 'debug', since: 41 });
  });

  it('reads and writes level, module and text in the route query', () => {
    const p = filtersToParams({ minLevel: 'warn', module: 'queue', text: 'timed out' });
    expect(p.toString()).toBe('level=warn&module=queue&q=timed+out');
    expect(filtersFromParams(p)).toEqual({ minLevel: 'warn', module: 'queue', text: 'timed out' });
    expect(filtersToParams({ minLevel: 'info', module: '', text: '' }).toString()).toBe('');
    expect(filtersToParams({ minLevel: 'info', module: '', text: '' }, new URLSearchParams('level=error&x=1')).toString()).toBe('x=1');
  });

  it('falls back to info for an unknown level', () => {
    expect(filtersFromParams(new URLSearchParams('level=loud'))).toEqual({ minLevel: 'info', module: '', text: '' });
    expect(filtersFromParams(new URLSearchParams(''))).toEqual({ minLevel: 'info', module: '', text: '' });
  });

  it('turns a server line into a viewer line and drops empty fields', () => {
    expect(toLogLine(line(3, { fields: { client: 'qbit', n: 2 } }))).toEqual(
      { seq: 3, at: '2026-12-08T03:15:00.123Z', level: 'info', module: 'queue', message: 'line 3', fields: { client: 'qbit', n: 2 } });
    expect(toLogLine(line(4)).fields).toBeUndefined();
  });
});

describe('LogTail', () => {
  let sources: FakeSource[];
  let frames: (() => void)[];
  const frame = (cb: () => void) => { frames.push(cb); return frames.length; };
  const flush = () => { const f = frames; frames = []; f.forEach((cb) => cb()); };

  beforeEach(() => { sources = []; frames = []; vi.useFakeTimers(); });
  afterEach(() => vi.useRealTimers());

  function tail(resync = vi.fn(async () => ({ lines: [] as ServerLogLine[], dropped: 0 }))) {
    const got = { batches: [] as number[][], states: [] as string[], dropped: 0 };
    const t = new LogTail({
      url: 'api/v1/system/logs/stream', source: (u) => { const s = new FakeSource(u); sources.push(s); return s; }, frame, offlineAfterMs: 1000,
      resync, onlines: (ls) => got.batches.push(ls.map((l) => l.seq)), onstate: (s) => got.states.push(s), ondropped: (n) => { got.dropped += n; },
    });
    return { t, got, resync };
  }

  it('opens a credentialed EventSource when no source is given', () => {
    const made: [string, EventSourceInit | undefined][] = [];
    vi.stubGlobal('EventSource', class extends FakeSource { constructor(u: string, init?: EventSourceInit) { super(u); made.push([u, init]); } });
    try {
      new LogTail({ url: 'api/v1/system/logs/stream', frame, offlineAfterMs: 1000, resync: vi.fn(), onlines: vi.fn(), onstate: vi.fn(), ondropped: vi.fn() }).start(0);
    } finally {
      vi.unstubAllGlobals();
    }
    expect(made).toEqual([['api/v1/system/logs/stream', { withCredentials: true }]]);
  });

  it('delivers the lines of one frame in one batch', () => {
    const { t, got } = tail();
    t.start(10);
    sources[0].open();
    sources[0].send('line', line(11));
    sources[0].send('line', line(12));
    sources[0].send('line', line(10)); // already shown
    expect(got.batches).toEqual([]);
    flush();
    sources[0].send('line', line(13));
    flush();
    expect(got.batches).toEqual([[11, 12], [13]]);
    expect(t.last).toBe(13);
  });

  it('reports the stream state: live, reconnecting, then offline', () => {
    const { t, got } = tail();
    t.start(0);
    sources[0].open();
    sources[0].fail();
    vi.advanceTimersByTime(999);
    expect(got.states).toEqual(['live', 'reconnecting']);
    vi.advanceTimersByTime(1);
    expect(got.states.at(-1)).toBe('offline');
    sources[0].fail(true);
    expect(got.states.at(-1)).toBe('offline');
  });

  it('counts gaps and catches up since the last line after a reconnect', async () => {
    const resync = vi.fn(async () => ({ lines: [line(6), line(7)], dropped: 4 }));
    const { t, got } = tail(resync);
    t.start(5);
    sources[0].open();
    expect(resync).not.toHaveBeenCalled();
    sources[0].send('gap', { dropped: 3 });
    sources[0].fail();
    sources[0].open();
    expect(resync).toHaveBeenCalledWith(5);
    await vi.waitFor(() => expect(got.batches).toEqual([[6, 7]]));
    expect(got.dropped).toBe(7);
    expect(got.states.at(-1)).toBe('live');
  });

  it('closes the stream on leave and sends nothing after', async () => {
    let answer!: (v: { lines: ServerLogLine[]; dropped: number }) => void;
    const resync = vi.fn(() => new Promise<{ lines: ServerLogLine[]; dropped: number }>((r) => { answer = r; }));
    const { t, got } = tail(resync);
    t.start(1);
    sources[0].open();
    sources[0].send('line', line(2));
    sources[0].fail();
    sources[0].open();
    t.close();
    expect(sources[0].closed).toBe(true);
    flush();
    answer({ lines: [line(3)], dropped: 0 });
    await Promise.resolve();
    vi.advanceTimersByTime(5000);
    expect(got.batches).toEqual([]);
    expect(sources).toHaveLength(1);
    sources[0].onerror?.(new Event('error'));
    sources[0].onopen?.(new Event('open'));
    expect(resync).toHaveBeenCalledTimes(1);
  });

  it('ignores lines it cannot read', () => {
    const { t, got } = tail();
    t.start(0);
    sources[0].listeners.get('line')!(new MessageEvent('line', { data: 'not json' }));
    flush();
    expect(got.batches).toEqual([]);
  });
});
