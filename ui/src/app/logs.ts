// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// System › Logs: the read query, the filters in the route query and the live tail. The tail hands
// over the lines that arrived within one animation frame as one batch, says whether the stream is
// live, and after a reconnect catches up on what it missed.
import type { Query } from './api/client';
import type { SourceLike } from './live.svelte';
import { logLevels, type LogFilter, type LogLevel, type LogLine } from '../lib/format/log';

export interface ServerLogLine {
  seq: number;
  at: string;
  level: 'debug' | 'info' | 'warn' | 'error';
  module: string;
  message: string;
  fields?: Record<string, string | number | boolean>;
  truncated?: boolean;
}

export interface LogsPage {
  next: number;
  dropped: number;
  modules: string[];
  file: { available: boolean; sizeBytes: number };
  lines: ServerLogLine[];
}

/** Every level from the server (the viewer filters in the page); `since` catches up after a gap. */
export const logsQuery = (since?: number): Query => (since ? { level: 'debug', since } : { level: 'debug' });

export function toLogLine(l: ServerLogLine): LogLine {
  const out: LogLine = { seq: l.seq, at: l.at, level: l.level, module: l.module, message: l.message };
  if (l.fields && Object.keys(l.fields).length) out.fields = l.fields;
  return out;
}

const isLevel = (s: string | null): s is LogLevel => logLevels.includes(s as LogLevel);

/** The viewer filters from `#/system/logs?level=warn&module=queue&q=…`; info and up by default. */
export function filtersFromParams(p: URLSearchParams): LogFilter {
  const level = p.get('level');
  return { minLevel: isLevel(level) ? level : 'info', module: p.get('module') || '', text: p.get('q') || '' };
}

/** Writes the filters over `base`, leaving the defaults out. */
export function filtersToParams(f: LogFilter, base?: URLSearchParams): URLSearchParams {
  const p = new URLSearchParams(base);
  const put = (k: string, v: string, skip: string) => (v && v !== skip ? p.set(k, v) : p.delete(k));
  put('level', f.minLevel, 'info');
  put('module', f.module, '');
  put('q', f.text, '');
  return p;
}

export type TailState = 'live' | 'reconnecting' | 'offline';

export interface TailOptions {
  url: string;
  source?: (url: string) => SourceLike;
  frame?: (cb: () => void) => unknown;
  /** How long a dropped stream reads as reconnecting before it is offline. */
  offlineAfterMs?: number;
  /** The lines after `since` the stream missed while it was away. */
  resync: (since: number) => Promise<{ lines: ServerLogLine[]; dropped: number }>;
  onlines: (lines: LogLine[]) => void;
  onstate: (s: TailState) => void;
  ondropped: (n: number) => void;
}

const CLOSED = 2;

export class LogTail {
  /** The newest sequence number handed over. */
  last = 0;
  readonly #o: TailOptions;
  #source: SourceLike | null = null;
  #pending: ServerLogLine[] = [];
  #scheduled = false;
  #lost = false;
  #closed = false;
  #timer: ReturnType<typeof setTimeout> | undefined;

  constructor(o: TailOptions) {
    this.#o = o;
  }

  /** Opens the stream; lines up to `since` are already shown. */
  start(since: number): void {
    this.last = since;
    const make = this.#o.source || ((u: string) => new EventSource(u, { withCredentials: true }));
    const src = make(this.#o.url);
    this.#source = src;
    src.onopen = () => this.#opened();
    src.onerror = () => this.#failed();
    src.addEventListener('line', (e) => this.#line(e));
    src.addEventListener('gap', (e) => this.#gap(e));
  }

  /** Stops for good: the stream closes and nothing more is delivered. */
  close(): void {
    this.#closed = true;
    clearTimeout(this.#timer);
    if (this.#source) {
      this.#source.onopen = this.#source.onerror = null;
      this.#source.close();
    }
    this.#source = null;
    this.#pending = [];
  }

  #line(e: MessageEvent) {
    const l = parse<ServerLogLine>(e.data);
    if (!l) return;
    this.#pending.push(l);
    if (this.#scheduled) return;
    this.#scheduled = true;
    (this.#o.frame ?? requestAnimationFrame)(() => this.#flush());
  }

  #gap(e: MessageEvent) {
    const g = parse<{ dropped: number }>(e.data);
    if (g?.dropped) this.#o.ondropped(g.dropped);
  }

  #flush() {
    this.#scheduled = false;
    const batch = this.#pending;
    this.#pending = [];
    this.#deliver(batch);
  }

  #deliver(lines: ServerLogLine[]) {
    const fresh = lines.filter((l) => l.seq > this.last);
    if (this.#closed || !fresh.length) return;
    this.last = fresh[fresh.length - 1].seq;
    this.#o.onlines(fresh.map(toLogLine));
  }

  #opened() {
    clearTimeout(this.#timer);
    this.#o.onstate('live');
    if (!this.#lost) return;
    this.#lost = false;
    void this.#o.resync(this.last).then((r) => {
      if (this.#closed) return;
      if (r.dropped) this.#o.ondropped(r.dropped);
      this.#deliver(r.lines);
    }, () => {});
  }

  #failed() {
    this.#lost = true;
    if (this.#source?.readyState === CLOSED) return this.#offline();
    this.#o.onstate('reconnecting');
    clearTimeout(this.#timer);
    this.#timer = setTimeout(() => this.#offline(), this.#o.offlineAfterMs ?? 20_000);
  }

  #offline() {
    clearTimeout(this.#timer);
    this.#o.onstate('offline');
  }
}

function parse<T>(data: unknown): T | undefined {
  try {
    return JSON.parse(String(data)) as T;
  } catch {
    return undefined;
  }
}
