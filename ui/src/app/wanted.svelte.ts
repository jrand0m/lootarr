// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// The state of a Wanted list screen and its searches: the selection, one row, or every item of the
// list. "Search all" asks first when the list is longer than one backlog run, then runs four
// searches at a time.
import type { Client } from './api/client';
import type { QualityChoices, SearchSummary, WantedKind, WantedSummary } from './api/types';
import type { ToastQueue } from '../lib/toast/toasts.svelte';
import { toApiError } from './api/client';
import { Resource } from './resource.svelte';
import { refetchOn, type LiveEvents } from './live.svelte';
import { budgetEstimate, qualityNames, searchMany, searchPath, searchToast, wantedCopy, type WantedCopy, type WantedReason } from './wanted';

export interface WantedSearchOptions {
  api: Client;
  toasts: ToastQueue;
  navigate: (path: string) => void;
  kind: WantedKind;
  noun: string;
  /** The backlog budget once the summary is loaded. */
  backlog: () => WantedSummary['backlog'] | undefined;
  /** Refetches the list after a batch. */
  reload: () => void;
}

/** A "Search all" waiting for its confirmation. */
export interface PendingAll {
  ids: number[];
  /** Hours the backlog would take; absent while the budget is unknown. */
  hours?: number;
  perRun?: number;
}

export class WantedSearch {
  searching = $state(false);
  pending = $state<PendingAll | undefined>();
  readonly #o: WantedSearchOptions;

  constructor(o: WantedSearchOptions) {
    this.#o = o;
  }

  /** Searches the ids, four at a time, and reports the outcome in one toast. */
  async run(ids: number[]): Promise<void> {
    const { api, toasts, navigate, kind, noun, reload } = this.#o;
    this.searching = true;
    const results = await searchMany(ids, (id) => api.post<SearchSummary>(searchPath(kind, id)));
    this.searching = false;
    const { grabbed, ...toast } = searchToast(noun, results);
    toasts.push({ ...toast, ...(grabbed ? { actionLabel: 'Open queue', onaction: () => navigate('/activity/queue') } : {}) });
    reload();
  }

  /** Lists every item of the list, then searches them now or, above one backlog run, asks first. */
  async all<T>(endpoint: string, idOf: (row: T) => number): Promise<void> {
    let ids: number[];
    try {
      ids = (await this.#o.api.all<T>(endpoint)).map(idOf);
    } catch (e) {
      this.#o.toasts.push({ message: "Couldn't list what to search", detail: toApiError(e).message, tone: 'error' });
      return;
    }
    const backlog = this.#o.backlog();
    const est = backlog ? budgetEstimate(ids.length, backlog) : undefined;
    if (est && !est.confirm) return this.run(ids);
    this.pending = { ids, hours: est?.hours, perRun: backlog?.perRun };
  }

  confirm(): void {
    const p = this.pending;
    this.pending = undefined;
    if (p) void this.run(p.ids);
  }

  cancel(): void {
    this.pending = undefined;
  }
}

/** What a Wanted list screen reads from the app context. */
export interface WantedContext {
  api: Client;
  toasts: ToastQueue;
  live: LiveEvents;
  navigate: (path: string) => void;
}

const kindLabels: Record<WantedKind, string> = { movie: 'Movies', tv: 'TV series', music: 'Artists' };

/**
 * One Wanted list screen's data: the list (paged by 200), the summary (kinds, mode, budget), the
 * quality names and the search actions. Call `start()` on mount; it returns the cleanup.
 */
export class WantedList<T> {
  rows = $state<T[]>([]);
  cursor = $state<string | undefined>();
  loadingMore = $state(false);
  loadedAt = $state<Date | undefined>();
  readonly copy: WantedCopy;
  readonly first: Resource<unknown>;
  readonly summary: Resource<WantedSummary>;
  readonly choices: Resource<QualityChoices>;
  readonly search: WantedSearch;
  readonly #c: WantedContext;

  constructor(c: WantedContext, readonly kind: WantedKind, readonly reason: WantedReason) {
    this.#c = c;
    this.copy = wantedCopy(reason, kind);
    this.first = new Resource(async (s) => {
      const p = await c.api.page<T>(this.copy.endpoint, undefined, 200, undefined, s);
      this.rows = p.items;
      this.cursor = p.nextCursor;
      this.loadedAt = new Date();
      return p;
    });
    this.summary = new Resource((s) => c.api.get<WantedSummary>('wanted/summary', undefined, s));
    this.choices = new Resource((s) => c.api.get<QualityChoices>('quality/choices', undefined, s));
    this.search = new WantedSearch({ ...c, kind, noun: this.copy.noun, backlog: () => this.summary.data?.backlog, reload: () => this.reload() });
  }

  /** The enabled kinds (every kind until the summary is read). */
  get kinds(): WantedKind[] {
    return this.summary.data?.kinds.map((k) => k.kind) ?? ['movie', 'tv', 'music'];
  }

  /** The kind's label when it runs in shadow mode. */
  get shadow(): string | undefined {
    return this.summary.data?.kinds.find((k) => k.kind === this.kind)?.mode === 'shadow' ? kindLabels[this.kind] : undefined;
  }

  /** "Search" or, in shadow mode, "Would search". */
  get verb(): string {
    return this.shadow ? 'Would search' : 'Search';
  }

  get names(): (id: string) => string {
    return qualityNames(this.choices.data, this.kind);
  }

  reload(): void {
    void this.first.load(true);
    void this.summary.load(true);
  }

  async more(): Promise<void> {
    if (!this.cursor || this.loadingMore) return;
    this.loadingMore = true;
    try {
      const p = await this.#c.api.page<T>(this.copy.endpoint, this.cursor, 200);
      this.rows = [...this.rows, ...p.items];
      this.cursor = p.nextCursor;
    } catch (e) {
      this.#c.toasts.push({ message: "Couldn't load more", detail: toApiError(e).message, tone: 'error' });
    } finally {
      this.loadingMore = false;
    }
  }

  start(): () => void {
    void this.first.load();
    void this.summary.load();
    if (this.reason === 'cutoff_unmet') void this.choices.load();
    return refetchOn(this.#c.live, ['item.*', 'import.completed', 'search.completed', 'file.deleted'], () => this.reload(), 800);
  }
}
