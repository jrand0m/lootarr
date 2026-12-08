<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Story helper: a LogViewer fed like the page feeds it from SSE (a line every 700 ms). -->
<script lang="ts">
  import LogViewer from '../components/organisms/LogViewer/LogViewer.svelte';
  import { logLines } from './log-lines';

  let { initial = 400, live = true }: { initial?: number; live?: boolean } = $props();
  // svelte-ignore state_referenced_locally
  let lines = $state(logLines(initial));
  $effect(() => {
    if (!live) return;
    const id = setInterval(() => { lines.push(...logLines(1, lines.length)); }, 700);
    return () => clearInterval(id);
  });
</script>

<LogViewer {lines} connection={live ? 'live' : 'offline'} height="24rem" />
