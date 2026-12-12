<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- System › Logs: the recent lines, then the live tail while the page is open; filters live in the URL. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import { loadLogViewer } from '../../../lib/components/organisms';
  import type { LogFilter, LogLine } from '../../../lib/format/log';
  import { currentRoute, replaceParams } from '../../../lib/route/hash';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { LogTail, filtersFromParams, filtersToParams, logsQuery, toLogLine, type LogsPage, type TailState } from '../../logs';

  /** The most the page keeps; older lines leave from the top. */
  const MAX_LINES = 50_000;
  const height = 'max(20rem, calc(100dvh - 18rem))';

  const { api } = app();
  const initial = filtersFromParams(currentRoute().params);
  let minLevel = $state(initial.minLevel);
  let module = $state(initial.module);
  let text = $state(initial.text);
  let lines = $state.raw<LogLine[]>([]);
  let dropped = $state(0);
  let connection = $state<TailState>('live');
  const page = new Resource((s) => api.get<LogsPage>('system/logs', logsQuery(), s));
  const viewer = loadLogViewer();
  const fileHref = $derived(page.data?.file.available ? api.url('system/logs/file') : undefined);

  let tail: LogTail | undefined;
  let left = false;
  onMount(() => {
    void start();
    return () => {
      left = true;
      tail?.close();
    };
  });

  async function start() {
    tail?.close();
    await page.load();
    if (left || !page.data) return;
    lines = page.data.lines.map(toLogLine);
    dropped = page.data.dropped;
    tail = new LogTail({
      url: api.url('system/logs/stream'),
      resync: (since) => api.get<LogsPage>('system/logs', logsQuery(since)),
      onlines: (ls) => { lines = [...lines, ...ls].slice(-MAX_LINES); },
      onstate: (s) => { connection = s; },
      ondropped: (n) => { dropped += n; },
    });
    tail.start(page.data.next);
  }

  const filtered = (f: LogFilter) => replaceParams(filtersToParams(f, currentRoute().params));
</script>

<div class="page">
  <header class="head">
    <h1>Logs</h1>
    <p class="desc">The most recent lines lootarr wrote, live while this page is open.</p>
  </header>
  {#if page.error && !page.data}
    <ErrorState title="Couldn't load the log" code={page.error.label} onretry={() => void start()} level={2}>{page.error.message}</ErrorState>
  {:else}
    {#if connection === 'offline'}
      <p class="stale" role="status">Live updates resume once lootarr answers again; the lines below stay as they were.</p>
    {/if}
    {#await viewer}
      <div class="skel" aria-busy="true" aria-label="Loading the log viewer">
        <Skeleton height="2.25rem" />
        <Skeleton shape="block" {height} />
      </div>
    {:then LogViewer}
      {#if page.loading && !page.data}
        <div class="skel" aria-busy="true" aria-label="Loading the log">
          <Skeleton height="2.25rem" />
          <Skeleton shape="block" {height} />
        </div>
      {:else}
        <LogViewer label="lootarr log" {lines} {connection} {fileHref} {dropped} {height} bind:minLevel bind:module bind:text onfilterchange={filtered} />
      {/if}
    {:catch}
      <ErrorState title="Couldn't load the log viewer" onretry={() => location.reload()} level={2}>Reload the page to try again.</ErrorState>
    {/await}
  {/if}
</div>

<style>
  .page { display: grid; gap: var(--space-4); min-width: 0; }
  .head { display: grid; gap: var(--space-1); }
  h1 { font-size: var(--text-xl); line-height: var(--leading-tight); }
  .desc { color: var(--ink-muted); font-size: var(--text-md); }
  .stale { font-size: var(--text-sm); color: var(--tone-warn-ink); }
  .skel { display: grid; gap: var(--space-2); }
</style>
