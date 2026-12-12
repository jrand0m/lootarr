<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Library › Unmapped files: files in root folders no item holds; adopt them in place or ignore them; live via scan and import events. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { toApiError } from '../../api/client';
  import type { AdoptResult, IgnoreResult, ItemRef, Suggestion, UnmappedEntry, UnmappedSummary } from '../../api/types';
  import type { KindState } from '../../migration';
  import type { MediaKind } from '../../../lib/tokens';
  import { adoptSummary, batches, ignoreSummary, occupiedIds, pickerOptions } from '../../unmapped';
  import UnmappedView, { type Pick } from './UnmappedView.svelte';

  const { api, live, toasts } = app();
  const PAGE = 200;
  const SCAN = 'library.scan';

  let show = $state<'listed' | 'ignored'>('listed');
  let rows = $state<UnmappedEntry[]>([]);
  let cursor = $state<string | undefined>();
  let loadingMore = $state(false);
  let loadedAt = $state<Date | undefined>();
  let selected = $state<string[]>([]);
  let picks = $state<Record<number, Pick>>({});
  let progress = $state<{ label: string; done: number; total: number } | undefined>();
  let scanRunning = $state<boolean | undefined>();
  let occupied = $state<{ id: number; items?: ItemRef[] }[]>([]);
  let occupiedCount = $state(0);
  const query = () => ({ ignored: show === 'ignored' ? 'true' : 'false' });
  const first = new Resource(async (s) => {
    const p = await api.page<UnmappedEntry>('library/unmapped', undefined, PAGE, query(), s);
    rows = p.items;
    cursor = p.nextCursor;
    loadedAt = new Date();
    return p;
  });
  const summary = new Resource((s) => api.get<UnmappedSummary>('library/unmapped/summary', undefined, s));
  const modes = new Resource((s) => api.list<KindState>('migration/modes', undefined, s));
  const reload = (quiet: boolean) => { void first.load(quiet); void summary.load(quiet); };
  async function more() {
    if (!cursor || loadingMore) return;
    loadingMore = true;
    try {
      const p = await api.page<UnmappedEntry>('library/unmapped', cursor, PAGE, query());
      rows = [...rows, ...p.items];
      cursor = p.nextCursor;
    } finally {
      loadingMore = false;
    }
  }
  onMount(() => {
    reload(false);
    void modes.load();
    const offs = [
      refetchOn(live, ['library.scanned', 'import.completed', 'file.deleted', 'file.restored', 'unmapped.adopted', 'unmapped.ignored'], () => {
        if (!progress) reload(true);
      }, 500),
      refetchOn(live, ['mediakind.mode_changed'], () => void modes.load(true)),
      live.on('job.updated', (ev) => {
        if (ev.data?.name === SCAN) scanRunning = Boolean(ev.data.running);
      }),
    ];
    return () => offs.forEach((off) => off());
  });

  const scanning = $derived(scanRunning ?? summary.data?.scanning ?? false);
  const shadowKinds = $derived((modes.data ?? []).filter((m) => m.mode === 'shadow').map((m) => m.kind as MediaKind));

  function onshow() {
    selected = [];
    reload(false);
  }

  async function scan() {
    try {
      await api.post(`jobs/${SCAN}/run`);
      scanRunning = true;
    } catch (e) {
      toasts.push({ message: "Couldn't start the scan", detail: toApiError(e).message, tone: 'error' });
    }
  }

  /** Runs a bulk request in batches of 100 under one progress bar. */
  async function inBatches<T, R>(label: string, list: T[], send: (batch: T[]) => Promise<R[]>): Promise<R[]> {
    const out: R[] = [];
    progress = { label, done: 0, total: list.length };
    try {
      for (const b of batches(list)) {
        out.push(...(await send(b)));
        progress = { label, done: out.length, total: list.length };
      }
    } finally {
      progress = undefined;
      reload(true);
    }
    return out;
  }

  async function adopt(entries: { id: number; items?: ItemRef[] }[], replace: boolean) {
    try {
      const results = await inBatches(replace ? 'Adopting and replacing' : 'Adopting', entries, async (b) =>
        (await api.post<{ results: AdoptResult[] }>('library/unmapped/adopt', { entries: b, replace })).results);
      toasts.push(adoptSummary(results));
      const ids = occupiedIds(results);
      occupied = entries.filter((e) => ids.includes(e.id));
      occupiedCount = occupied.length;
    } catch (e) {
      toasts.push({ message: "Couldn't adopt the files", detail: toApiError(e).message, tone: 'error' });
    }
  }

  async function ignore(ids: number[], ignored: boolean) {
    try {
      const results = await inBatches(ignored ? 'Ignoring' : 'Listing again', ids, async (b) =>
        (await api.post<{ results: IgnoreResult[] }>('library/unmapped/ignore', { ids: b, ignored })).results);
      toasts.push({ message: ignoreSummary(results, ignored), tone: 'ok' });
    } catch (e) {
      toasts.push({ message: ignored ? "Couldn't ignore the files" : "Couldn't list the files again", detail: toApiError(e).message, tone: 'error' });
    }
  }

  const search = (entry: UnmappedEntry) => async (q: string, signal: AbortSignal) =>
    pickerOptions(await api.get<Suggestion[]>(`library/unmapped/${entry.id}/candidates`, { q }, signal));
</script>

<UnmappedView {rows} summary={summary.data} loading={first.loading && !first.data} error={first.data ? undefined : first.error?.message}
  errorCode={first.error?.label} onretry={first.retry} hasMore={!!cursor} {loadingMore} onloadmore={more}
  staleSince={first.error && first.data ? loadedAt : undefined} offline={live.connection === 'offline'} bind:show {onshow} {scanning} onscan={scan}
  {progress} {shadowKinds} bind:selected bind:picks bind:occupied={occupiedCount} {search} onadopt={adopt}
  onreplace={() => void adopt(occupied, true)} onignore={ignore} />
