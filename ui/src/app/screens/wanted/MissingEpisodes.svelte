<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Wanted › Missing and Cutoff unmet (TV): monitored episodes that aired with no file, or with a file below the cutoff; search one, the selection or all. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import MediaKindIcon from '../../../lib/components/atoms/MediaKindIcon/MediaKindIcon.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import type { Column, SortState } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import { emptyFilter, type FilterFacet, type FilterState } from '../../../lib/filters/url';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import type { Download, WantedEpisode } from '../../api/types';
  import type { ScreenProps } from '../../screen';
  import { applyList } from '../../list';
  import { episodeCode, queueDetail, queuedEpisodes } from '../../tv';
  import { reasonOf, wantedPath } from '../../wanted';
  import { WantedList } from '../../wanted.svelte';
  import KindSwitch from './KindSwitch.svelte';
  import WantedBanners from './WantedBanners.svelte';
  import CutoffCell, { cutoffCells } from './CutoffCell.svelte';
  import SearchAllDialog from './SearchAllDialog.svelte';

  let { screen }: ScreenProps = $props();
  const ctx = app();
  const { api, live, navigate } = ctx;
  // svelte-ignore state_referenced_locally
  const list = new WantedList<WantedEpisode>(ctx, 'tv', reasonOf(screen));
  const cutoff = list.reason === 'cutoff_unmet';
  const queue = new Resource((s) => api.all<Download>('queue', { signal: s }));
  const queued = $derived(queuedEpisodes(queue.data ?? []));

  onMount(() => {
    const offs = [list.start()];
    if (!cutoff) {
      void queue.load();
      offs.push(refetchOn(live, ['download.*', 'grab.sent', 'import.*'], () => void queue.load(true), 800));
    }
    return () => offs.forEach((off) => off());
  });

  let filter = $state<FilterState>(emptyFilter());
  let sort = $state<SortState | undefined>(cutoff ? { column: 'series', direction: 'asc' } : { column: 'air', direction: 'desc' });
  let selected = $state<string[]>([]);
  const facets = $derived<FilterFacet[]>([
    { id: 'series', label: 'Series', options: [...new Map(list.rows.map((p) => [String(p.series.id), p.series.title]))].map(([value, label]) => ({ value, label })) },
  ]);
  const code = (r: WantedEpisode) => episodeCode(r.episode.season, r.episode.number);
  const aired = (r: WantedEpisode) => (r.episode.airAt ? Date.parse(r.episode.airAt) : 0);
  const rows = $derived(applyList(list.rows, filter, sort, {
    text: (r) => `${r.series.title} ${code(r)} ${r.episode.title}`,
    facets: { series: (r) => String(r.series.id) },
    sortKeys: { series: (r) => `${r.series.title} ${code(r)}`, air: aired, searched: (r) => Date.parse(r.search?.lastSearched ?? '') || 0 },
  }));
  const head: Column<WantedEpisode>[] = [
    { id: 'series', label: 'Series', sortable: true, value: (r) => r.series.title, phone: 'title' },
    { id: 'code', label: 'Episode', width: '6rem', value: code, phone: 'meta' },
    { id: 'title', label: 'Title', value: (r) => r.episode.title || 'To be announced', phone: 'hidden' },
  ];
  const columns: Column<WantedEpisode>[] = cutoff ? [...head,
    { id: 'quality', label: 'Quality', width: '14rem', phone: 'meta' },
    { id: 'searched', label: 'Last searched', width: '8.5rem', sortable: true, value: (r) => r.search?.lastSearched ?? '', phone: 'trailing' },
    { id: 'result', label: 'Last result', width: '10rem', phone: 'hidden' },
  ] : [...head,
    { id: 'status', label: 'Status', width: '11rem', value: (r) => (queued.has(r.episode.id) ? 'Queued' : 'Missing'), phone: 'meta' },
    { id: 'air', label: 'Aired', width: '8rem', sortable: true, value: (r) => r.episode.airAt ?? '—', phone: 'trailing' },
  ];
</script>

{#snippet cell(r: WantedEpisode, c: Column<WantedEpisode>)}
  {#if c.id === 'series'}
    <span class="title"><MediaKindIcon kind="tv" /><a href="#/library/tv/{r.series.id}">{r.series.title}</a></span>
  {:else if c.id === 'code'}<span class="num">{code(r)}</span>
  {:else if cutoff && cutoffCells.has(c.id)}<CutoffCell row={r} column={c.id} names={list.names} />
  {:else if c.id === 'status'}{@const d = queued.get(r.episode.id)}<StatusBadge family="item" value={d ? 'queued' : 'missing'} detail={d && queueDetail(d)} size="sm" appearance="plain" />
  {:else if c.id === 'air'}{#if r.episode.airAt}<Timestamp value={r.episode.airAt} />{:else}—{/if}
  {:else}{c.value?.(r)}{/if}
{/snippet}

<ListPage title={list.copy.title} description={list.rows.length ? list.copy.describe(list.rows.length, !!list.cursor) : undefined}
  {facets} bind:filter bind:sort bind:selected syncUrl searchLabel="Filter wanted episodes" placeholder="Filter by series or episode"
  {rows} {columns} rowKey={(r) => String(r.episode.id)} {cell} selectable noun="episode"
  loading={list.first.loading && !list.first.data} error={list.first.error?.message} errorCode={list.first.error?.label} onretry={list.first.retry}
  hasMore={!!list.cursor} loadingMore={list.loadingMore} onloadmore={() => list.more()} onopen={(r) => navigate(`/library/tv/${r.series.id}`)}
  onaction={(a, r) => (a === 'search' ? list.search.run([r.episode.id]) : navigate(`/library/tv/${r.series.id}`))}
  rowActions={() => [{ id: 'search', label: `${list.verb} now`, icon: 'search', hint: 'S' }, { id: 'open', label: 'Open series', icon: 'arrow-right' }]}>
  {#snippet banner()}<WantedBanners connection={live.connection} loadedAt={list.loadedAt} shadow={list.shadow} />{/snippet}
  {#snippet actions()}<KindSwitch current="tv" reason={list.reason} kinds={list.kinds} />{#if list.rows.length}<Button variant="primary" icon="search" loading={list.search.searching}
    disabled={list.search.searching} onclick={() => list.search.all<WantedEpisode>(list.copy.endpoint, (r) => r.episode.id)}>{list.verb} all</Button>{/if}{/snippet}
  {#snippet bulkActions(keys)}
    <Button size="sm" variant="primary" icon="search" disabled={list.search.searching} onclick={() => { void list.search.run(keys.map(Number)); selected = []; }}>{list.verb} {keys.length}</Button>
  {/snippet}
  {#snippet empty()}
    <EmptyState title={list.copy.emptyTitle} icon="check-circle" level={2}>
      {list.copy.emptyBody}
      {#snippet actions()}{#if cutoff}<Button href="#{wantedPath('missing', 'tv')}">Open Missing</Button>{/if}{/snippet}
    </EmptyState>
  {/snippet}
</ListPage>

<SearchAllDialog search={list.search} noun={list.copy.noun} />

<style>
  .title { display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
  .title a { color: var(--ink); text-decoration: none; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .title a:hover { text-decoration: underline; }
</style>
