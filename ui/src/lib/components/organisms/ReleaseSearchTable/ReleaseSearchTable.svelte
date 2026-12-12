<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  ReleaseSearchTable: the releases a free search found across every indexer, on DataTable
  (virtualised, phone list mode). A release several indexers returned shows once, its first
  indexer named and the others counted ("+2", all names on hover). Sorts on size, age and seeders;
  Ctrl/Cmd+Enter grabs the focused row, Space opens its grab with the reasons in view.

    <ReleaseSearchTable rows={search.rows} bind:sort ongrab={(row, focus) => …} parseHref={(row) => …} />
-->
<script lang="ts" module>
  import type { Column, SortState } from '../DataTable/DataTable.svelte';

  export interface SearchRelease {
    id: string;
    title: string;
    protocol: 'torrent' | 'usenet' | 'source';
    size: number;
    publishedAt: string;
    categories?: number[];
    seeders: number;
    peers: number;
    /** Indexer flags: freeleech, internal, scene. */
    flags?: string[];
  }
  /** One release, with every indexer that returned it. */
  export interface SearchRow { key: string; release: SearchRelease; indexers: { key: string; name: string }[] }
  /** Where the grab dialog puts focus: its Grab button or the decision's reasons. */
  export type GrabFocus = 'grab' | 'reasons';

  const by: Record<string, (r: SearchRow) => number> = {
    size: (r) => r.release.size,
    // Age ascending: the youngest release first.
    age: (r) => -Date.parse(r.release.publishedAt),
    seeders: (r) => r.release.seeders,
  };

  /** The rows in the chosen order; arrival order for no sort or a column without one. */
  export function sortRows(rows: SearchRow[], sort: SortState | undefined): SearchRow[] {
    const f = sort && by[sort.column];
    if (!f) return rows;
    const sign = sort.direction === 'desc' ? -1 : 1;
    return rows.slice().sort((a, b) => sign * (f(a) - f(b)));
  }

  const protocols = { torrent: 'Torrent', usenet: 'Usenet', source: 'Direct' } as const;
  const families: [number, string][] = [[2000, 'Movies'], [3000, 'Audio'], [5000, 'TV'], [7000, 'Books']];
  /** The family of a standard category: 2040 is Movies. */
  export function categoryName(cats: number[] | undefined): string {
    const c = cats?.[0];
    if (c === undefined) return '';
    const fam = families.find(([base]) => c >= base && c < base + 1000);
    return fam ? fam[1] : String(c);
  }

  const columns: Column<SearchRow>[] = [
    { id: 'title', label: 'Release', value: (r) => r.release.title, phone: 'title' },
    { id: 'indexers', label: 'Indexers', width: '10rem', value: (r) => r.indexers.map((x) => x.name).join(', '), priority: 2 },
    { id: 'protocol', label: 'Protocol', width: '6rem', value: (r) => protocols[r.release.protocol], priority: 0 },
    { id: 'size', label: 'Size', width: '6rem', align: 'end', sortable: true, value: (r) => r.release.size, phone: 'trailing', priority: 3 },
    { id: 'age', label: 'Age', width: '6rem', align: 'end', sortable: true, value: (r) => r.release.publishedAt, priority: 2 },
    { id: 'seeders', label: 'Seeders', width: '6.5rem', align: 'end', sortable: true, value: (r) => r.release.seeders, priority: 3 },
    { id: 'category', label: 'Category', width: '6rem', value: (r) => categoryName(r.release.categories), priority: 1 },
  ];
</script>

<script lang="ts">
  import DataTable from '../DataTable/DataTable.svelte';
  import Quantity from '../../atoms/Quantity/Quantity.svelte';
  import StatusBadge from '../../atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../../atoms/Timestamp/Timestamp.svelte';
  import Tooltip from '../../atoms/Tooltip/Tooltip.svelte';
  import { formatCount } from '../../../format/quantity';
  import type { ActionItem } from '../../molecules/ActionMenu/ActionMenu.svelte';

  interface Props {
    rows: SearchRow[];
    sort?: SortState;
    onsort?: (sort: SortState) => void;
    /** Opens the grab of a row; focus says what the dialog shows first. */
    ongrab?: (row: SearchRow, focus: GrabFocus) => void;
    /** Where "Show parse" leads for a row. */
    parseHref?: (row: SearchRow) => string;
    /** Follows a "Show parse" link (default: sets the location). */
    onnavigate?: (href: string) => void;
    /** The kind is in shadow mode: the grab only records what it would do. */
    shadow?: boolean;
    loading?: boolean;
    mode?: 'auto' | 'table' | 'list';
    height?: string;
    /** Fixed "now" for stories and tests. */
    now?: Date;
  }
  let {
    rows, sort = $bindable(), onsort, ongrab, parseHref, onnavigate = (href) => (location.href = href), shadow = false,
    loading = false, mode = 'auto', height, now,
  }: Props = $props();

  const shown = $derived(sortRows(rows, sort));
  const grabLabel = $derived(shadow ? 'Would grab…' : 'Grab…');
  const actions = $derived.by(() => {
    const items: ActionItem[] = [];
    if (ongrab) items.push({ id: 'grab', label: grabLabel, icon: 'download', hint: 'Ctrl+Enter' });
    if (parseHref) items.push({ id: 'parse', label: 'Show parse', icon: 'eye' });
    return items;
  });
  function onaction(id: string, row: SearchRow) {
    if (id === 'grab') ongrab?.(row, 'grab');
    else if (id === 'parse' && parseHref) onnavigate(parseHref(row));
  }
  const rowKeys = $derived(ongrab ? {
    'Ctrl+Enter': (r: SearchRow) => ongrab(r, 'grab'),
    'Meta+Enter': (r: SearchRow) => ongrab(r, 'grab'),
    Space: (r: SearchRow) => ongrab(r, 'reasons'),
  } : undefined);
</script>

<DataTable rows={shown} {columns} rowKey={(r) => r.key} label="Releases found" noun="release" bind:sort {onsort} {loading} {mode} {height}
  rowActions={actions.length ? () => actions : undefined} {onaction} {rowKeys}>
  {#snippet cell(r, c)}
    {#if c.id === 'title'}
      <span class="tcell">
        <span class="title" title={r.release.title} dir="auto">{r.release.title}</span>
        {#each r.release.flags ?? [] as f (f)}<StatusBadge label={f} icon="bolt" size="sm" appearance="plain" />{/each}
      </span>
    {:else if c.id === 'indexers'}
      {@const all = r.indexers.map((x) => x.name).join(', ')}
      <span class="ix">
        {#if r.indexers.length > 1}
          <Tooltip text={all}>
            {#snippet children(t)}
              <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
              <span {...t} tabindex="0" data-all={all}>{r.indexers[0].name} <span class="more num">+{r.indexers.length - 1}</span></span>
            {/snippet}
          </Tooltip>
        {:else}<span data-all={all}>{r.indexers[0]?.name ?? ''}</span>{/if}
      </span>
    {:else if c.id === 'size'}<Quantity kind="bytes" value={r.release.size} />
    {:else if c.id === 'age'}<Timestamp value={r.release.publishedAt} focusable={false} {now} />
    {:else if c.id === 'seeders'}
      {#if r.release.protocol === 'torrent'}<span class="num">{formatCount(r.release.seeders)} / {formatCount(r.release.peers)}</span>{:else}—{/if}
    {:else}{c.value?.(r) || '—'}{/if}
  {/snippet}
</DataTable>

<style>
  .tcell { display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
  .title { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; unicode-bidi: plaintext; }
  .ix { display: inline-flex; min-width: 0; white-space: nowrap; }
  .more { color: var(--ink-muted); }
</style>
