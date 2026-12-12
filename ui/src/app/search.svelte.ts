// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Free search state for the Search screen: the query lives in the page URL, one search streams
// every indexer's progress and releases as they arrive, a release found on several indexers is one
// row. A grab names a library item first: the server decides the release for that item, then the
// grab goes through that kind's own grab path with its override rules.
import type { SourceProgress } from '../lib/components/molecules/SourceProgressStrip/SourceProgressStrip.svelte';
import type { PickerOption } from '../lib/components/molecules/AsyncPicker/AsyncPicker.svelte';
import type { DialogAnswer } from '../lib/components/organisms/GrabItemDialog/GrabItemDialog.svelte';
import type { SearchRow } from '../lib/components/organisms/ReleaseSearchTable/ReleaseSearchTable.svelte';
import type { ToastInput } from '../lib/toast/toasts.svelte';
import type { MediaKind } from '../lib/tokens';
import { currentRoute, replaceParams } from '../lib/route/hash';
import { toApiError, type ApiError, type Client } from './api/client';
import type { Decided, Release } from './api/types';
import { toPanel } from './interactive.svelte';

/** What the owner searches for. Empty lists mean every indexer, every category. */
export interface SearchQuery { q: string; kind: string; indexers: string[]; cats: string[] }

/** A release as a free search returns it. */
export type FoundRelease = Release & { categories?: number[]; flags?: string[] };
/** One release as one indexer returned it; `key` names the same release across indexers. */
export interface FoundResult { key: string; release: FoundRelease; indexer: { key: string; name: string } }

/** One indexer's state in a free search. */
export interface Outcome {
  source: string;
  name: string;
  state: 'pending' | 'queued' | 'ok' | 'skipped' | 'failed' | 'timeout';
  reason?: 'disabled' | 'unavailable' | 'kind' | 'query_limit' | 'rate_limit';
  until?: string;
  count: number;
  ms: number;
  errorClass?: string;
  message?: string;
  final: boolean;
}

/** The last line of a free search. */
export interface FreeSummary {
  done: true; indexers: number; ok: number; skipped: number; failed: number; timedOut: number; releases: number; truncated: boolean;
}

/** One line of the free search stream. */
export type SearchLine =
  | { record: FoundResult }
  | { source: Outcome }
  | { error: { source: string; message: string } }
  | { summary: FreeSummary };

/** Where the screen stands. */
export type SearchStatus = 'idle' | 'loading' | 'results' | 'partial' | 'empty' | 'error' | 'noIndexers';

/** The grab call a decision hands back: send `body` to `path` to grab. */
export interface GrabAnswer {
  decision: Decided;
  grab: { method: string; path: string; body: Record<string, unknown> };
  mode: 'active' | 'shadow' | 'disabled';
}

/** A library item a release can be grabbed for. */
export interface Suggestion { kind: MediaKind; id: number; title: string; year?: number; subtitle?: string; matched: boolean }
/** The item a grab names. */
export interface ItemRef { kind: string; id: number }

/** A decision for an item, or why there is none. */
export type DecideResult = { answer: GrabAnswer } | { error: string; expired?: boolean };

/** How a grab ended. */
export type GrabOutcome =
  | { outcome: 'sent' | 'shadowed' }
  | { outcome: 'confirm' | 'refused' | 'expired' | 'failed'; message: string; reasons: string[] };

const list = (v: string | null): string[] => (v ? v.split(',').filter(Boolean) : []);

/** Reads the query from the page URL. */
export function readQuery(params: URLSearchParams = currentRoute().params): SearchQuery {
  return { q: params.get('q') ?? '', kind: params.get('kind') ?? '', indexers: list(params.get('indexers')), cats: list(params.get('cats')) };
}

/** The query on top of `base`: empty parts are left out. */
export function queryParams(query: SearchQuery, base: URLSearchParams = new URLSearchParams()): URLSearchParams {
  const p = new URLSearchParams(base);
  const parts: [string, string][] = [['q', query.q.trim()], ['kind', query.kind], ['indexers', query.indexers.join(',')], ['cats', query.cats.join(',')]];
  for (const [k, v] of parts) {
    if (v) p.set(k, v); else p.delete(k);
  }
  return p;
}

/** A search needs words. */
export const canSearch = (query: SearchQuery): boolean => query.q.trim() !== '';

const kinds: { value: MediaKind; label: string; noun: string }[] = [
  { value: 'movie', label: 'Movies', noun: 'movie' },
  { value: 'tv', label: 'TV', noun: 'TV' },
  { value: 'music', label: 'Music', noun: 'music' },
  { value: 'book', label: 'Books', noun: 'book' },
];

/** The kinds a search can be narrowed to: the enabled ones, in menu order. */
export function kindOptions(enabled: string[]): { value: MediaKind; label: string }[] {
  return kinds.filter((k) => enabled.includes(k.value)).map(({ value, label }) => ({ value, label }));
}

/** Adds one indexer's copy of a release: a new release is appended, a known one gains the indexer and keeps its place. */
export function mergeResult(rows: SearchRow[], r: FoundResult): SearchRow[] {
  const i = rows.findIndex((x) => x.key === r.key);
  if (i < 0) return [...rows, { key: r.key, release: r.release, indexers: [r.indexer] }];
  const row = rows[i];
  const indexers = row.indexers.some((x) => x.key === r.indexer.key) ? row.indexers : [...row.indexers, r.indexer];
  const release = { ...row.release, seeders: Math.max(row.release.seeders, r.release.seeders) };
  return rows.map((x, j) => (j === i ? { ...row, release, indexers } : x));
}

/** Why an indexer was not asked, in words. */
function skipReason(o: Outcome, kind: string): string | undefined {
  switch (o.reason) {
    case 'query_limit': return 'query limit used up';
    case 'rate_limit': return 'waiting out a rate limit';
    case 'disabled': return 'switched off';
    case 'unavailable': return o.message || 'not running';
    case 'kind': {
      const k = kinds.find((x) => x.value === kind);
      return k ? `serves no ${k.noun} categories` : 'serves none of these categories';
    }
    default: return o.message;
  }
}

/** One indexer's outcome as the progress strip shows it. */
export function toSource(o: Outcome, kind: string): SourceProgress {
  return {
    id: o.source, name: o.name || o.source, state: o.state, final: o.final,
    count: o.state === 'ok' ? o.count : undefined, ms: o.final ? o.ms : undefined,
    reason: o.state === 'skipped' ? skipReason(o, kind) : o.message,
    until: o.until, untilLabel: o.reason === 'query_limit' ? 'resets' : undefined,
  };
}

/** A library item as a picker option ("movie:42"). */
export function toOption(s: Suggestion): PickerOption {
  const description = [s.subtitle, s.year, s.matched ? 'named by the release' : ''].filter(Boolean).join(' · ');
  return { value: `${s.kind}:${s.id}`, label: s.title, description: description || undefined, kind: s.kind };
}

/** The item a picker option names. */
export function fromOption(o: PickerOption): ItemRef {
  const [kind, id] = o.value.split(':');
  return { kind, id: Number(id) };
}

/** What the grab dialog shows for a decision: an accepted release is the first of one. */
export function dialogAnswer(r: DecideResult): DialogAnswer {
  if (!('answer' in r)) return r;
  return { decision: toPanel(r.answer.decision, 0, 1) };
}

const reasonsOf = (e: ApiError): string[] =>
  ((e.body.decision as { reasons?: { message: string }[] } | undefined)?.reasons ?? []).map((r) => r.message);

/** Reads why a grab did not go through. */
export function grabOutcome(e: unknown): GrabOutcome {
  const x = toApiError(e);
  if (x.code === 'shadowed') return { outcome: 'shadowed' };
  const outcome = x.code === 'confirm_required' ? 'confirm' : x.status === 403 ? 'refused' : x.status === 404 ? 'expired' : 'failed';
  return { outcome, message: x.message, reasons: outcome === 'failed' ? [] : reasonsOf(x) };
}

/** The toast that tells how a grab ended; a sent grab offers the queue, a recorded one the history. */
export function grabToast(o: GrabOutcome, title: string, go: (path: string) => void): ToastInput {
  switch (o.outcome) {
    case 'sent': return { message: `Grab sent: ${title}`, tone: 'ok', actionLabel: 'Open queue', onaction: () => go('/activity/queue') };
    case 'shadowed': return { message: `Would grab ${title} (shadow mode)`, tone: 'info', actionLabel: 'Open history', onaction: () => go('/activity/history') };
    case 'refused': return { message: 'lootarr will not grab this release', detail: o.reasons.join('; ') || o.message, tone: 'error' };
    case 'confirm': return { message: 'The grab needs your confirmation', detail: o.reasons.join('; ') || o.message, tone: 'warn' };
    case 'expired': return { message: 'The grab was not sent', detail: 'The search results expired. Run the search again.', tone: 'error' };
    default: return { message: 'The grab was not sent', detail: o.message, tone: 'error' };
  }
}

/** The API path of a grab call ("/api/v1/grabs" → "grabs"). */
const apiPath = (path: string): string => path.replace(/^\/?api\/v1\//, '');

export class ReleaseSearch {
  rows = $state<SearchRow[]>([]);
  sources = $state<SourceProgress[]>([]);
  summary = $state<FreeSummary | undefined>();
  error = $state<ApiError | undefined>();
  streaming = $state(false);
  started = $state(false);
  readonly #api: Client;
  #ctl: AbortController | undefined;
  #kind = '';

  constructor(api: Client) {
    this.#api = api;
  }

  /** The indexers that ended without an answer. */
  get failures(): SourceProgress[] {
    return this.sources.filter((s) => s.state === 'failed' || s.state === 'timeout');
  }

  get status(): SearchStatus {
    if (this.error) return 'error';
    const s = this.summary;
    if (this.rows.length) return this.failures.length ? 'partial' : 'results';
    if (!s) return this.streaming ? 'loading' : 'idle';
    if (s.indexers === 0) return 'noIndexers';
    return s.ok === 0 && this.failures.length ? 'error' : 'empty';
  }

  /** Runs a search, stopping the one before; the query goes into the page URL. */
  async run(query: SearchQuery): Promise<void> {
    if (!canSearch(query)) return;
    this.stop();
    const ctl = new AbortController();
    this.#ctl = ctl;
    this.#kind = query.kind;
    this.rows = [];
    this.sources = [];
    this.summary = undefined;
    this.error = undefined;
    this.streaming = true;
    this.started = true;
    replaceParams(queryParams(query, currentRoute().params));
    try {
      for await (const line of this.#api.stream<SearchLine>(`search/releases?${queryParams(query)}`, ctl.signal)) this.#take(line);
    } catch (e) {
      if (!ctl.signal.aborted) this.error = toApiError(e);
    } finally {
      if (this.#ctl === ctl) this.streaming = false;
    }
  }

  /** Stops the running search (a new search, or the owner left the screen). */
  stop(): void {
    this.#ctl?.abort();
    this.#ctl = undefined;
    this.streaming = false;
  }

  #take(line: SearchLine): void {
    if ('record' in line) this.rows = mergeResult(this.rows, line.record);
    else if ('source' in line) this.#source(toSource(line.source, this.#kind));
    else if ('summary' in line) this.summary = line.summary;
  }

  #source(s: SourceProgress): void {
    const i = this.sources.findIndex((x) => x.id === s.id);
    this.sources = i < 0 ? [...this.sources, s] : this.sources.map((x, j) => (j === i ? s : x));
  }

  /** Library items for a release: the ones its title names first, then those matching the typed text. */
  async suggest(title: string, q: string, kind: string): Promise<PickerOption[]> {
    const items = await this.#api.list<Suggestion>('search/items', { title, q, kind });
    return items.map(toOption);
  }

  /** What automation decides for a release and an item, with the call that grabs it. */
  async decide(releaseId: string, item: ItemRef): Promise<DecideResult> {
    try {
      return { answer: await this.#api.post<GrabAnswer>('search/decisions', { releaseId, item }) };
    } catch (e) {
      const x = toApiError(e);
      return x.code === 'release_expired' ? { error: x.message, expired: true } : { error: x.message };
    }
  }

  /** Sends a decided grab; `confirm` only after the owner confirmed an override. */
  async grab(answer: GrabAnswer, confirm: boolean): Promise<GrabOutcome> {
    const body = confirm ? { ...answer.grab.body, confirm: true } : answer.grab.body;
    try {
      await this.#api.post(apiPath(answer.grab.path), body);
      return { outcome: 'sent' };
    } catch (e) {
      return grabOutcome(e);
    }
  }
}
