<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Wanted › Missing and Cutoff unmet (movies): monitored movies with no file, or with a file below the profile's cutoff; search one, the selection or all. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import MediaKindIcon from '../../../lib/components/atoms/MediaKindIcon/MediaKindIcon.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import type { Column, SortState } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import { emptyFilter, type FilterFacet, type FilterState } from '../../../lib/filters/url';
  import { app, profileName } from '../../context.svelte';
  import { toApiError } from '../../api/client';
  import type { Movie, WantedEntry } from '../../api/types';
  import type { ScreenProps } from '../../screen';
  import { availableAt } from '../../model';
  import { applyList } from '../../list';
  import { reasonOf, wantedPath } from '../../wanted';
  import { WantedList } from '../../wanted.svelte';
  import KindSwitch from './KindSwitch.svelte';
  import WantedBanners from './WantedBanners.svelte';
  import CutoffCell, { cutoffCells } from './CutoffCell.svelte';
  import SearchAllDialog from './SearchAllDialog.svelte';

  let { screen }: ScreenProps = $props();
  const ctx = app();
  const { api, live, movies, profiles, toasts, navigate } = ctx;
  // svelte-ignore state_referenced_locally
  const list = new WantedList<WantedEntry>(ctx, 'movie', reasonOf(screen));
  const cutoff = list.reason === 'cutoff_unmet';

  onMount(() => {
    if (!profiles.data) void profiles.load();
    return list.start();
  });

  let filter = $state<FilterState>(emptyFilter());
  let sort = $state<SortState | undefined>(cutoff ? { column: 'title', direction: 'asc' } : { column: 'available', direction: 'desc' });
  let selected = $state<string[]>([]);
  const facets = $derived<FilterFacet[]>([
    { id: 'profile', label: 'Profile', options: (profiles.data ?? []).map((p) => ({ value: p.key, label: p.name })) },
  ]);
  const since = (m: Movie) => availableAt(m) ?? 0;
  const rows = $derived(applyList(list.rows, filter, sort, {
    text: (e) => `${e.movie.title} ${e.movie.year}`,
    facets: { profile: (e) => e.movie.profileKey },
    sortKeys: { title: (e) => e.movie.title, available: (e) => since(e.movie), searched: (e) => Date.parse(e.search?.lastSearched ?? '') || 0 },
  }));

  const head: Column<WantedEntry>[] = [
    { id: 'title', label: 'Item', sortable: true, value: (r) => r.movie.title, phone: 'title' },
    { id: 'year', label: 'Year', width: '4.5rem', align: 'end', value: (r) => (r.movie.year ? String(r.movie.year) : '—'), phone: 'hidden' },
    { id: 'profile', label: 'Profile', width: '7rem', value: (r) => profileName(profiles.data, r.movie.profileKey), phone: 'hidden' },
  ];
  const columns: Column<WantedEntry>[] = cutoff ? [...head,
    { id: 'quality', label: 'Quality', width: '14rem', phone: 'meta' },
    { id: 'searched', label: 'Last searched', width: '8.5rem', sortable: true, value: (r) => r.search?.lastSearched ?? '', phone: 'trailing' },
    { id: 'result', label: 'Last result', width: '10rem', phone: 'hidden' },
  ] : [...head,
    { id: 'available', label: 'Available', width: '8rem', sortable: true, value: (r) => String(since(r.movie)), phone: 'meta' },
    { id: 'searched', label: 'Last searched', width: '8.5rem', sortable: true, value: (r) => r.search?.lastSearched ?? '', phone: 'hidden' },
    { id: 'next', label: 'Next search', width: '8rem', value: (r) => r.search?.nextEligible ?? '', phone: 'hidden' },
  ];

  async function unmonitor(ids: number[]) {
    try {
      for (const id of ids) movies.upsert(await api.put<Movie>(`movies/${id}`, { monitored: false }));
      toasts.push({ message: `Stopped monitoring ${ids.length} ${ids.length === 1 ? 'movie' : 'movies'}`, tone: 'ok',
        onundo: () => { void Promise.all(ids.map((id) => api.put(`movies/${id}`, { monitored: true }))).then(() => list.reload()); } });
      list.reload();
    } catch (e) {
      toasts.push({ message: 'Monitoring was not changed', detail: toApiError(e).message, tone: 'error' });
    }
  }
</script>

{#snippet cell(r: WantedEntry, c: Column<WantedEntry>)}
  {#if c.id === 'title'}
    <span class="title"><MediaKindIcon kind="movie" /><a href="#/library/movies/{r.movie.id}">{r.movie.title}</a></span>
  {:else if cutoff && cutoffCells.has(c.id)}<CutoffCell row={r} column={c.id} names={list.names} />
  {:else if c.id === 'available'}
    {#if since(r.movie)}<Timestamp value={since(r.movie)} />{:else}Announced{/if}
  {:else if c.id === 'searched'}
    {#if r.search?.lastSearched}<Timestamp value={r.search.lastSearched} />{:else}Never{/if}
  {:else if c.id === 'next'}
    {#if r.search?.nextEligible && Date.parse(r.search.nextEligible) > Date.now()}<Timestamp value={r.search.nextEligible} />{:else}Next backlog run{/if}
  {:else}{c.value?.(r)}{/if}
{/snippet}

<ListPage title={list.copy.title} description={list.rows.length ? list.copy.describe(list.rows.length, !!list.cursor) : undefined} {facets} bind:filter bind:sort bind:selected syncUrl
  searchLabel="Filter wanted" placeholder="Filter by title" {rows} {columns} rowKey={(r) => String(r.movie.id)} {cell} selectable noun="movie"
  loading={list.first.loading && !list.first.data} error={list.first.error?.message} errorCode={list.first.error?.label} onretry={list.first.retry}
  hasMore={!!list.cursor} loadingMore={list.loadingMore} onloadmore={() => list.more()} onopen={(r) => navigate(`/library/movies/${r.movie.id}`)}
  onaction={(a, r) => (a === 'search' ? list.search.run([r.movie.id]) : unmonitor([r.movie.id]))}
  rowActions={() => [{ id: 'search', label: `${list.verb} now`, icon: 'search', hint: 'S' }, { id: 'unmonitor', label: 'Stop monitoring', icon: 'eye-off' }]}>
  {#snippet banner()}<WantedBanners connection={live.connection} loadedAt={list.loadedAt} shadow={list.shadow} />{/snippet}
  {#snippet actions()}<KindSwitch current="movie" reason={list.reason} kinds={list.kinds} />{#if list.rows.length}<Button variant="primary" icon="search" loading={list.search.searching}
    disabled={list.search.searching} onclick={() => list.search.all<WantedEntry>(list.copy.endpoint, (r) => r.movie.id)}>{list.verb} all</Button>{/if}{/snippet}
  {#snippet bulkActions(keys)}
    <Button size="sm" variant="primary" icon="search" onclick={() => { void list.search.run(keys.map(Number)); selected = []; }}>{list.verb} {keys.length}</Button>
    <Button size="sm" icon="eye-off" onclick={() => { void unmonitor(keys.map(Number)); selected = []; }}>Stop monitoring</Button>
  {/snippet}
  {#snippet empty()}
    <EmptyState title={list.copy.emptyTitle} icon="check-circle" level={2}>
      {list.copy.emptyBody}
      {#snippet actions()}{#if cutoff}<Button href="#{wantedPath('missing', 'movie')}">Open Missing</Button>{/if}{/snippet}
    </EmptyState>
  {/snippet}
</ListPage>

<SearchAllDialog search={list.search} noun={list.copy.noun} />

<style>
  .title { display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
  .title a { color: var(--ink); text-decoration: none; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .title a:hover { text-decoration: underline; }
</style>
