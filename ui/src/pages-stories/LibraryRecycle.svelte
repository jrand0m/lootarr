<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Library › Recycle area in each state the page can be in. -->
<script lang="ts" module>
  export type Scenario = 'dry-run' | 'live' | 'selection' | 'restore' | 'purge' | 'loading' | 'empty' | 'error' | 'stale' | 'disconnected';
</script>

<script lang="ts">
  import Shell from './Shell.svelte';
  import RecycleView from '../app/screens/library/RecycleView.svelte';
  import { NOW, nowDate } from '../lib/storybook/fixtures';
  import { recycledLiveRows, recycledRows, recycleLiveSummary, recycleSummary } from '../lib/storybook/library-fixtures';

  let { scenario = 'dry-run' }: { scenario?: Scenario } = $props();
  const live = $derived(scenario === 'live' || scenario === 'purge');
  const rows = $derived(scenario === 'loading' || scenario === 'empty' || scenario === 'error' ? [] : live ? recycledLiveRows : recycledRows);
  const summary = $derived(scenario === 'empty' ? { ...recycleSummary, count: 0, size: 0 } : scenario === 'loading' || scenario === 'error' ? undefined : live ? recycleLiveSummary : recycleSummary);
  // svelte-ignore state_referenced_locally
  let selected = $state(scenario === 'selection' || scenario === 'purge' ? ['43', '44'] : []);
</script>

<Shell path="/library/recycle" connection={scenario === 'disconnected' ? 'offline' : 'live'} offlineSince={scenario === 'disconnected' ? new Date(NOW - 4 * 60_000).toISOString() : undefined}>
  <RecycleView {rows} {summary} now={nowDate} bind:selected loading={scenario === 'loading'}
    error={scenario === 'error' ? 'lootarr did not answer (HTTP 503).' : undefined} errorCode={scenario === 'error' ? 'HTTP 503' : undefined}
    staleSince={scenario === 'stale' ? new Date(NOW - 12 * 60_000) : undefined} offline={scenario === 'disconnected'}
    restoring={scenario === 'restore' ? recycledRows[0] : undefined} purging={scenario === 'purge' ? recycledLiveRows.slice(2, 4) : undefined} />
</Shell>
