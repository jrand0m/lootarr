<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): System › Logs. The log viewer is heavy and loads on
     demand; a skeleton holds its place meanwhile. The live states feed lines through the
     same per-frame batching the screen uses. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import Skeleton from '../lib/components/atoms/Skeleton/Skeleton.svelte';
  import ErrorState from '../lib/components/molecules/ErrorState/ErrorState.svelte';
  import { loadLogViewer } from '../lib/components/organisms';
  import type { LogLevel, LogLine } from '../lib/format/log';
  import { logLines } from '../lib/storybook/log-lines';
  import { LogTail, type ServerLogLine } from '../app/logs';
  import type { SourceLike } from '../app/live.svelte';

  interface Props {
    loading?: boolean;
    live?: boolean;
    connection?: 'live' | 'reconnecting' | 'offline';
    minLevel?: LogLevel;
    module?: string;
    text?: string;
    paused?: boolean;
    noFile?: boolean;
    failed?: boolean;
    empty?: boolean;
    dropped?: number;
  }
  let {
    loading = false, live = false, connection = 'live', minLevel = 'info', module = '', text = '', paused = false,
    noFile = false, failed = false, empty = false, dropped = 0,
  }: Props = $props();

  // svelte-ignore state_referenced_locally
  let lines = $state.raw<LogLine[]>(empty ? [] : logLines(400));
  // svelte-ignore state_referenced_locally
  let following = $state(!paused);
  const height = 'max(20rem, calc(100dvh - 18rem))';

  /** A stand-in stream that sends one line every 700 ms. */
  function source(): SourceLike {
    const s: SourceLike & { line?: (e: MessageEvent) => void } = {
      readyState: 1, onopen: null, onerror: null,
      addEventListener: (type, fn) => { if (type === 'line') s.line = fn; },
      close: () => clearInterval(id),
    };
    let n = lines.length;
    const id = setInterval(() => {
      const l = logLines(1, n++)[0];
      s.line?.(new MessageEvent('line', { data: JSON.stringify({ ...l, at: new Date(l.at).toISOString() } as ServerLogLine) }));
    }, 700);
    return s;
  }
  $effect(() => {
    if (!live && !paused) return;
    const tail = new LogTail({ url: '', source, resync: async () => ({ lines: [], dropped: 0 }), onlines: (ls) => { lines = [...lines, ...ls]; }, onstate: () => {}, ondropped: () => {} });
    tail.start(lines.length - 1);
    return () => tail.close();
  });
  // svelte-ignore state_referenced_locally
  const viewer = loading ? new Promise<never>(() => {}) : loadLogViewer();
</script>

<Shell path="/system/logs">
  <div class="page">
    <header class="head">
      <h1>Logs</h1>
      <p class="desc">The most recent lines lootarr wrote, live while this page is open.</p>
    </header>
    {#if failed}
      <ErrorState title="Couldn't load the log" code="HTTP 503 · unavailable" onretry={() => {}} level={2}>lootarr is not answering. Check that the server is running and reachable.</ErrorState>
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
        <LogViewer label="lootarr log" {lines} {connection} {minLevel} {module} {text} {dropped} bind:following {height} fileHref={noFile ? undefined : '#log-file'} />
      {:catch}
        <ErrorState title="Couldn't load the log viewer" onretry={() => location.reload()} level={2}>Reload the page to try again.</ErrorState>
      {/await}
    {/if}
  </div>
</Shell>

<style>
  .page { display: grid; gap: var(--space-4); min-width: 0; }
  .head { display: grid; gap: var(--space-1); }
  h1 { font-size: var(--text-xl); line-height: var(--leading-tight); }
  .desc { color: var(--ink-muted); font-size: var(--text-md); }
  .stale { font-size: var(--text-sm); color: var(--tone-warn-ink); }
  .skel { display: grid; gap: var(--space-2); }
</style>
