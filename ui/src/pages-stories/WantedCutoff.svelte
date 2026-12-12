<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Wanted › Cutoff unmet, with the quality step per row, search
     selected, and search all asking first above one backlog run. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import ListPage from '../lib/components/templates/ListPage/ListPage.svelte';
  import Button from '../lib/components/atoms/Button/Button.svelte';
  import MediaKindIcon from '../lib/components/atoms/MediaKindIcon/MediaKindIcon.svelte';
  import Timestamp from '../lib/components/atoms/Timestamp/Timestamp.svelte';
  import Banner from '../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../lib/components/molecules/EmptyState/EmptyState.svelte';
  import QualityStep from '../lib/components/molecules/QualityStep/QualityStep.svelte';
  import ConfirmDialog from '../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import type { Column } from '../lib/components/organisms/DataTable/DataTable.svelte';
  import { nowDate } from '../lib/storybook/fixtures';
  import { cutoffRows, type CutoffRow } from '../lib/storybook/wanted-fixtures';

  interface Props { empty?: boolean; selected?: string[]; searchAllOpen?: boolean; shadow?: boolean; stale?: boolean; error?: boolean; loading?: boolean }
  let { empty = false, selected = [], searchAllOpen = false, shadow = false, stale = false, error = false, loading = false }: Props = $props();

  // svelte-ignore state_referenced_locally
  let confirm = $state(searchAllOpen);
  // svelte-ignore state_referenced_locally
  const rows = empty || error || loading ? [] : cutoffRows;
  // svelte-ignore state_referenced_locally
  const verb = shadow ? 'Would search' : 'Search';

  const columns: Column<CutoffRow>[] = [
    { id: 'title', label: 'Item', value: (r) => r.title, phone: 'title' },
    { id: 'profile', label: 'Profile', width: '5rem', value: (r) => r.profile, phone: 'hidden' },
    { id: 'quality', label: 'Quality', width: '14rem', phone: 'meta' },
    { id: 'searched', label: 'Last searched', width: '8.5rem', value: (r) => r.lastSearched, phone: 'trailing' },
    { id: 'result', label: 'Last result', width: '14rem', value: (r) => r.lastResult, phone: 'hidden' },
  ];
</script>

{#snippet cell(r: CutoffRow, c: Column<CutoffRow>)}
  {#if c.id === 'title'}
    <span class="title"><MediaKindIcon kind={r.kind} /><span class="t">{#if r.parent}<span class="parent">{r.parent}</span>{/if}<span>{r.title}</span></span></span>
  {:else if c.id === 'quality'}<QualityStep size="sm" current={r.current} cutoff={r.cutoff} />
  {:else if c.id === 'searched'}{#if r.lastSearched}<Timestamp value={r.lastSearched} now={nowDate} />{:else}Never{/if}
  {:else}{c.value?.(r)}{/if}
{/snippet}

<Shell path="/wanted/cutoff">
  <ListPage title="Cutoff unmet" description={rows.length ? `${rows.length} movies and episodes below their quality cutoff` : undefined} searchLabel="Filter wanted"
    {rows} {columns} rowKey={(r) => r.id} {cell} {selected} selectable noun="item" {loading}
    error={error ? 'The server did not answer.' : undefined} errorCode={error ? 'HTTP 503 · unavailable' : undefined} onretry={() => {}}
    rowActions={() => [{ id: 'search', label: `${verb} now`, icon: 'search', hint: 'S' }, { id: 'open', label: 'Open', icon: 'arrow-right' }]}>
    {#snippet banner()}
      {#if stale}<Banner preset="stale">Showing the list from 14:05; live updates are paused.</Banner>{/if}
      {#if shadow}<Banner preset="shadow">Movies run in shadow mode: searches record what they would grab and send nothing to a download client.</Banner>{/if}
    {/snippet}
    {#snippet actions()}
      <nav class="kinds" aria-label="Media kind">
        <Button size="sm" icon="film" variant="secondary" href="#/wanted/cutoff" aria-current="page">Movies</Button>
        <Button size="sm" icon="tv" variant="ghost" href="#/wanted/cutoff/tv">TV</Button>
      </nav>
      {#if rows.length}<Button variant="primary" icon="search" onclick={() => (confirm = true)}>{verb} all</Button>{/if}
    {/snippet}
    {#snippet bulkActions(keys)}<Button size="sm" variant="primary" icon="search">{verb} {keys.length}</Button>{/snippet}
    {#snippet empty()}
      <EmptyState title="Everything you have meets its cutoff." icon="check-circle" level={2}>
        Movies appear here while their files are below the quality their profile works towards.
        {#snippet actions()}<Button href="#/wanted/missing">Open Missing</Button>{/snippet}
      </EmptyState>
    {/snippet}
  </ListPage>

  <ConfirmDialog bind:open={confirm} variant="primary" title="Search all {rows.length} movies?" confirmLabel="Search {rows.length} movies" undoable={false}
    consequences={[`${rows.length} items. The hourly backlog would take about 2 hours to search them (30 an hour).`, 'Search now runs them all straight away, 4 at a time.',
      'Accepted releases are grabbed straight away; feed sync keeps running meanwhile.']}
    onconfirm={() => (confirm = false)} oncancel={() => (confirm = false)} />
</Shell>

<style>
  .title { display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
  .t { display: flex; gap: var(--space-1-5); min-width: 0; overflow: hidden; white-space: nowrap; }
  .t span { overflow: hidden; text-overflow: ellipsis; }
  .parent { color: var(--ink-muted); flex: none; }
  .kinds { display: inline-flex; gap: var(--space-1); }
</style>
