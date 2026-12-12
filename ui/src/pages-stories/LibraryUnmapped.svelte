<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Library › Unmapped files in each state the page can be in. -->
<script lang="ts" module>
  export type Scenario = 'grouped' | 'selection' | 'adopt-confirm' | 'bulk' | 'shadow' | 'ignored' | 'scanning' | 'not-scanned' | 'loading' | 'empty'
    | 'error' | 'stale' | 'disconnected';
</script>

<script lang="ts">
  import Shell from './Shell.svelte';
  import UnmappedView from '../app/screens/library/UnmappedView.svelte';
  import type { PickerSearch } from '../lib/components/molecules/AsyncPicker/AsyncPicker.svelte';
  import { NOW, nowDate } from '../lib/storybook/fixtures';
  import { ignoredRows, notScannedSummary, unmappedRows, unmappedSummary } from '../lib/storybook/library-fixtures';
  import { pickerOptions } from '../app/unmapped';

  let { scenario = 'grouped' }: { scenario?: Scenario } = $props();
  const blank = $derived(['loading', 'empty', 'error', 'not-scanned'].includes(scenario));
  const rows = $derived(blank ? [] : scenario === 'ignored' ? ignoredRows : unmappedRows);
  const summary = $derived(scenario === 'loading' || scenario === 'error' ? undefined
    : scenario === 'not-scanned' ? notScannedSummary
    : scenario === 'empty' ? { ...unmappedSummary, count: 0, ignored: 0, roots: unmappedSummary.roots.map((r) => ({ ...r, available: true, count: 0 })) }
    : unmappedSummary);
  // svelte-ignore state_referenced_locally
  let selected = $state(['selection', 'adopt-confirm', 'bulk', 'shadow', 'ignored'].includes(scenario) ? (scenario === 'ignored' ? ['9'] : ['1', '2', '5']) : []);
  // svelte-ignore state_referenced_locally
  let show = $state<'listed' | 'ignored'>(scenario === 'ignored' ? 'ignored' : 'listed');
  const search = () => (async (q) => pickerOptions(unmappedRows.flatMap((r) => r.suggestions ?? []).filter((s) => s.label.toLowerCase().includes(q.toLowerCase())))) as PickerSearch;
</script>

<Shell path="/library/unmapped" connection={scenario === 'disconnected' ? 'offline' : 'live'} offlineSince={scenario === 'disconnected' ? new Date(NOW - 4 * 60_000).toISOString() : undefined}>
  <UnmappedView {rows} {summary} now={nowDate} bind:selected bind:show {search} loading={scenario === 'loading'}
    error={scenario === 'error' ? 'lootarr did not answer (HTTP 503).' : undefined} errorCode={scenario === 'error' ? 'HTTP 503' : undefined}
    staleSince={scenario === 'stale' ? new Date(NOW - 12 * 60_000) : undefined} offline={scenario === 'disconnected'} scanning={scenario === 'scanning'}
    progress={scenario === 'bulk' ? { label: 'Adopting', done: 100, total: 240 } : undefined} shadowKinds={scenario === 'shadow' ? ['movie', 'tv'] : []}
    picks={scenario === 'grouped' ? { 4: { label: 'Dockside Nights (2019)', items: [{ kind: 'movie', id: 14 }] } } : {}}
    occupied={scenario === 'adopt-confirm' ? 3 : 0} />
</Shell>
