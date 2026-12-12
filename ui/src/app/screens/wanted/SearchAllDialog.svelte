<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Wanted lists: confirms a "Search all" longer than one backlog run, with the count and the backlog's estimate. -->
<script lang="ts">
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import type { WantedSearch } from '../../wanted.svelte';
  import { count } from '../../tv';

  let { search, noun }: { search: WantedSearch; noun: string } = $props();
  const p = $derived(search.pending);
  const n = $derived(p?.ids.length ?? 0);
</script>

<ConfirmDialog open={!!p} variant="primary" title="Search all {count(n, noun)}?" confirmLabel="Search {count(n, noun)}" undoable={false}
  consequences={[
    p?.hours ? `${count(n, 'item')}. The hourly backlog would take about ${count(p.hours, 'hour')} to search them (${p.perRun} an hour).` : `${count(n, 'item')} to search.`,
    'Search now runs them all straight away, 4 at a time.',
    'Accepted releases are grabbed straight away; feed sync keeps running meanwhile.',
  ]}
  onconfirm={() => search.confirm()} oncancel={() => search.cancel()} />
