<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Wanted › Missing and Cutoff unmet (music): monitored albums that are out with tracks still missing, or below the cutoff; search one, the selection or all. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import MediaKindIcon from '../../../lib/components/atoms/MediaKindIcon/MediaKindIcon.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import type { Column, SortState } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import { emptyFilter, type FilterFacet, type FilterState } from '../../../lib/filters/url';
  import { app } from '../../context.svelte';
  import type { WantedAlbum } from '../../api/types';
  import type { ScreenProps } from '../../screen';
  import { applyList } from '../../list';
  import { albumYear } from '../../music';
  import { reasonOf, wantedPath } from '../../wanted';
  import { WantedList } from '../../wanted.svelte';
  import KindSwitch from './KindSwitch.svelte';
  import WantedBanners from './WantedBanners.svelte';
  import CutoffCell, { cutoffCells } from './CutoffCell.svelte';
  import SearchAllDialog from './SearchAllDialog.svelte';

  let { screen }: ScreenProps = $props();
  const ctx = app();
  const { live, navigate } = ctx;
  // svelte-ignore state_referenced_locally
  const list = new WantedList<WantedAlbum>(ctx, 'music', reasonOf(screen));
  const cutoff = list.reason === 'cutoff_unmet';
  onMount(() => list.start());

  let filter = $state<FilterState>(emptyFilter());
  let sort = $state<SortState | undefined>(cutoff ? { column: 'artist', direction: 'asc' } : { column: 'year', direction: 'desc' });
  let selected = $state<string[]>([]);
  const facets = $derived<FilterFacet[]>([
    { id: 'artist', label: 'Artist', options: [...new Map(list.rows.map((r) => [String(r.artist.id), r.artist.name]))].map(([value, label]) => ({ value, label })) },
  ]);
  const rows = $derived(applyList(list.rows, filter, sort, {
    text: (r) => `${r.artist.name} ${r.album.title}`,
    facets: { artist: (r) => String(r.artist.id) },
    sortKeys: { artist: (r) => `${r.artist.name} ${r.album.title}`, year: (r) => albumYear(r.album), searched: (r) => Date.parse(r.search?.lastSearched ?? '') || 0 },
  }));
  const head: Column<WantedAlbum>[] = [
    { id: 'artist', label: 'Artist', sortable: true, value: (r) => r.artist.name, phone: 'meta' },
    { id: 'album', label: 'Album', value: (r) => r.album.title, phone: 'title' },
  ];
  const columns: Column<WantedAlbum>[] = cutoff ? [...head,
    { id: 'quality', label: 'Quality', width: '14rem', phone: 'meta' },
    { id: 'searched', label: 'Last searched', width: '8.5rem', sortable: true, value: (r) => r.search?.lastSearched ?? '', phone: 'trailing' },
    { id: 'result', label: 'Last result', width: '10rem', phone: 'hidden' },
  ] : [...head,
    { id: 'year', label: 'Year', width: '5rem', sortable: true, value: (r) => albumYear(r.album) || '—', phone: 'hidden' },
    { id: 'tracks', label: 'Tracks on disk', width: '8rem', value: (r) => (r.album.trackCount ? `${r.files} of ${r.album.trackCount}` : '—'), phone: 'trailing' },
  ];
</script>

{#snippet cell(r: WantedAlbum, c: Column<WantedAlbum>)}
  {#if c.id === 'album'}
    <span class="title"><MediaKindIcon kind="music" /><a href="#/library/music/albums/{r.album.id}">{r.album.title}</a></span>
  {:else if cutoff && cutoffCells.has(c.id)}<CutoffCell row={r} column={c.id} names={list.names} />
  {:else}{c.value?.(r)}{/if}
{/snippet}

<ListPage title={list.copy.title} description={list.rows.length ? list.copy.describe(list.rows.length, !!list.cursor) : undefined}
  {facets} bind:filter bind:sort bind:selected syncUrl searchLabel="Filter wanted albums" placeholder="Filter by artist or album"
  {rows} {columns} rowKey={(r) => String(r.album.id)} {cell} selectable noun="album"
  loading={list.first.loading && !list.first.data} error={list.first.error?.message} errorCode={list.first.error?.label} onretry={list.first.retry}
  hasMore={!!list.cursor} loadingMore={list.loadingMore} onloadmore={() => list.more()} onopen={(r) => navigate(`/library/music/albums/${r.album.id}`)}
  onaction={(a, r) => (a === 'search' ? list.search.run([r.album.id]) : navigate(`/library/music/albums/${r.album.id}`))}
  rowActions={() => [{ id: 'search', label: `${list.verb} now`, icon: 'search', hint: 'S' }, { id: 'open', label: 'Open album', icon: 'arrow-right' }]}>
  {#snippet banner()}<WantedBanners connection={live.connection} loadedAt={list.loadedAt} shadow={list.shadow} />{/snippet}
  {#snippet actions()}<KindSwitch current="music" reason={list.reason} kinds={list.kinds} />{#if list.rows.length}<Button variant="primary" icon="search" loading={list.search.searching}
    disabled={list.search.searching} onclick={() => list.search.all<WantedAlbum>(list.copy.endpoint, (r) => r.album.id)}>{list.verb} all</Button>{/if}{/snippet}
  {#snippet bulkActions(keys)}
    <Button size="sm" variant="primary" icon="search" disabled={list.search.searching} onclick={() => { void list.search.run(keys.map(Number)); selected = []; }}>{list.verb} {keys.length}</Button>
  {/snippet}
  {#snippet empty()}
    <EmptyState title={list.copy.emptyTitle} icon="check-circle" level={2}>
      {list.copy.emptyBody}
      {#snippet actions()}{#if cutoff}<Button href="#{wantedPath('missing', 'music')}">Open Missing</Button>{/if}{/snippet}
    </EmptyState>
  {/snippet}
</ListPage>

<SearchAllDialog search={list.search} noun={list.copy.noun} />

<style>
  .title { display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
  .title a { color: var(--ink); text-decoration: none; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .title a:hover { text-decoration: underline; }
</style>
