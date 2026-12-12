<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  TorrentArchiveTable: every torrent lootarr has seen in a download client, newest seen first, on
  DataTable. Filter chips (all, in the client, grabbed, not grabbed, removed) above the rows; more
  rows load by cursor. A row opens to its details: the magnet is fetched only then and shown in a
  CopyableValue (masked until shown for a private torrent, whose magnet carries the tracker passkey;
  copy is off with a tooltip when none is stored), the info hash, and how it left the client.
  Re-download and Forget sit in the row's actions; both are off while the client still holds it.
-->
<script lang="ts" module>
  export type ArchiveFilter = 'all' | 'in-client' | 'grabbed' | 'not-grabbed' | 'removed';
  export const archiveFilters: { value: ArchiveFilter; label: string }[] = [
    { value: 'all', label: 'All' }, { value: 'in-client', label: 'In client' }, { value: 'grabbed', label: 'Grabbed' },
    { value: 'not-grabbed', label: 'Not grabbed' }, { value: 'removed', label: 'Removed' },
  ];

  export interface ArchiveRow {
    id: number;
    name: string;
    client: string;
    infoHash: string;
    category: string;
    size: number;
    phase: string;
    grabbed: boolean;
    /** '' until compared with the library. */
    verdict: string;
    firstSeen: string;
    lastSeen: string;
    inClient: boolean;
    private: boolean;
    removal?: { at: string; reason: string; by: string; filesRemoved: number; filesKept: number } | null;
  }
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import Button from '../../atoms/Button/Button.svelte';
  import Chip from '../../atoms/Chip/Chip.svelte';
  import CopyableValue from '../../atoms/CopyableValue/CopyableValue.svelte';
  import Icon from '../../atoms/Icon/Icon.svelte';
  import IconButton from '../../atoms/IconButton/IconButton.svelte';
  import Quantity from '../../atoms/Quantity/Quantity.svelte';
  import StatusBadge from '../../atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../../atoms/Timestamp/Timestamp.svelte';
  import Tooltip from '../../atoms/Tooltip/Tooltip.svelte';
  import EmptyState from '../../molecules/EmptyState/EmptyState.svelte';
  import PropertyList, { type Property } from '../../molecules/PropertyList/PropertyList.svelte';
  import RemovalNote from '../../molecules/RemovalNote/RemovalNote.svelte';
  import type { ActionItem } from '../../molecules/ActionMenu/ActionMenu.svelte';
  import DataTable, { type Column } from '../DataTable/DataTable.svelte';

  interface Props {
    rows: ArchiveRow[];
    filter?: ArchiveFilter;
    onfilterchange?: (filter: ArchiveFilter) => void;
    /** Fetches the stored magnet of a row; '' when none is stored. Called once per row, when it opens. */
    loadmagnet: (row: ArchiveRow) => Promise<string>;
    onredownload?: (row: ArchiveRow) => void;
    onforget?: (row: ArchiveRow) => void;
    loading?: boolean;
    error?: string;
    errorCode?: string;
    onretry?: () => void;
    hasMore?: boolean;
    loadingMore?: boolean;
    onloadmore?: () => void;
    height?: string;
    /** Shown when the archive is empty with no filter. */
    empty?: Snippet;
    /** Fixed "now" for stories and tests. */
    now?: Date;
  }
  let {
    rows, filter = $bindable('all'), onfilterchange, loadmagnet, onredownload, onforget, loading = false, error, errorCode, onretry,
    hasMore = false, loadingMore = false, onloadmore, height = 'max(22rem, calc(100dvh - 20rem))', empty, now,
  }: Props = $props();

  type Magnet = { state: 'loading' } | { state: 'ready'; value: string } | { state: 'error' };
  let magnets = $state<Record<number, Magnet>>({});
  let expanded = $state<string[]>([]);

  async function fetchMagnet(row: ArchiveRow) {
    magnets[row.id] = { state: 'loading' };
    try {
      magnets[row.id] = { state: 'ready', value: await loadmagnet(row) };
    } catch {
      magnets[row.id] = { state: 'error' };
    }
  }
  function onexpandchange(keys: string[]) {
    for (const k of keys) {
      const row = rows.find((r) => String(r.id) === k);
      if (row && !magnets[row.id]) void fetchMagnet(row);
    }
  }

  function choose(f: ArchiveFilter) {
    if (f === filter) return;
    filter = f;
    onfilterchange?.(f);
  }

  const columns: Column<ArchiveRow>[] = [
    { id: 'name', label: 'Name', value: (r) => r.name, phone: 'title' },
    { id: 'client', label: 'Client', width: '8rem', value: (r) => r.client, phone: 'hidden', priority: 1 },
    { id: 'size', label: 'Size', width: '5.5rem', align: 'end', value: (r) => r.size, phone: 'meta', priority: 2 },
    { id: 'phase', label: 'In the client', width: '10rem', value: (r) => r.phase, phone: 'trailing' },
    { id: 'grabbed', label: 'Grabbed', width: '6rem', value: (r) => (r.grabbed ? 'Yes' : 'No'), phone: 'hidden', priority: 1 },
    { id: 'verdict', label: 'Library', width: '9.5rem', value: (r) => r.verdict, phone: 'hidden', priority: 2 },
    { id: 'seen', label: 'Last seen', width: '7rem', value: (r) => r.lastSeen, phone: 'meta', priority: 3 },
  ];

  const rowActions = (r: ArchiveRow): ActionItem[] => [
    { id: 'redownload', label: r.inClient ? 'Re-download (the client holds it)' : 'Re-download', icon: 'download', disabled: r.inClient || !onredownload },
    { id: 'forget', label: r.inClient ? 'Forget (once it leaves the client)' : 'Forget', icon: 'trash', danger: true, group: 'forget', disabled: r.inClient || !onforget },
  ];
  function onaction(action: string, r: ArchiveRow) {
    if (action === 'redownload') onredownload?.(r);
    else if (action === 'forget') onforget?.(r);
  }

  const facts = (r: ArchiveRow): Property[] => [
    { key: 'magnet', label: 'Magnet', custom: true },
    { key: 'hash', label: 'Info hash', value: r.infoHash, mono: true, copy: true },
    { key: 'category', label: 'Category', value: r.category },
    { key: 'client', label: 'Client', value: r.client },
    { key: 'first', label: 'First seen', value: r.firstSeen, custom: true },
  ];
</script>

{#snippet magnetValue(r: ArchiveRow)}
  {@const m = magnets[r.id]}
  {#if !m || m.state === 'loading'}
    <span class="loading" aria-busy="true">Loading the magnet…</span>
  {:else if m.state === 'error'}
    <span class="row">Couldn't load the magnet <Button size="sm" variant="ghost" icon="refresh" onclick={() => fetchMagnet(r)}>Try again</Button></span>
  {:else if m.value}
    <span class="row">
      <CopyableValue value={m.value} label="Magnet of {r.name}" secret={r.private} />
      {#if r.private}
        <Tooltip text="Private torrent: its magnet carries your tracker passkey. Keep it to yourself.">
          {#snippet children(trigger)}
            <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
            <span class="hint" tabindex="0" {...trigger}><Icon name="lock" size="sm" label="Private torrent" /></span>
          {/snippet}
        </Tooltip>
      {/if}
    </span>
  {:else}
    <Tooltip text="No magnet stored for this torrent: the client never reported one.">
      {#snippet children(trigger)}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <span class="row off" tabindex="0" {...trigger}>No magnet stored <IconButton icon="copy" label="Copy magnet of {r.name}" size="sm" disabled tooltip={false} /></span>
      {/snippet}
    </Tooltip>
  {/if}
{/snippet}

{#snippet cell(r: ArchiveRow, c: Column<ArchiveRow>)}
  {#if c.id === 'name'}<span class="nm"><span class="name" title={r.name}>{r.name}</span>{#if r.private}<StatusBadge label="Private" icon="lock" tone="neutral" size="sm" appearance="plain" />{/if}</span>
  {:else if c.id === 'size'}{#if r.size}<Quantity kind="bytes" value={r.size} />{:else}—{/if}
  {:else if c.id === 'phase'}<StatusBadge family="torrentPhase" value={r.phase} size="sm" appearance="plain" />
  {:else if c.id === 'verdict'}<StatusBadge family="torrentVerdict" value={r.verdict || 'unchecked'} size="sm" appearance="plain" />
  {:else if c.id === 'seen'}<Timestamp value={r.lastSeen} {now} />
  {:else}{c.value?.(r)}{/if}
{/snippet}

{#snippet detail(r: ArchiveRow)}
  <div class="detail">
    <PropertyList density="compact" label="Details of {r.name}" items={facts(r)}>
      {#snippet value(p)}
        {#if p.key === 'magnet'}{@render magnetValue(r)}{:else}<Timestamp value={r.firstSeen} mode="absolute" />{/if}
      {/snippet}
    </PropertyList>
    {#if r.removal}<RemovalNote at={r.removal.at} client={r.client} reason={r.removal.reason} by={r.removal.by} filesRemoved={r.removal.filesRemoved} filesKept={r.removal.filesKept} {now} />{/if}
  </div>
{/snippet}

{#snippet toolbar()}
  <div class="chips" role="group" aria-label="Show">
    {#each archiveFilters as f (f.value)}<Chip label={f.label} selected={filter === f.value} onclick={() => choose(f.value)} />{/each}
  </div>
{/snippet}

{#snippet emptyState()}
  {#if filter !== 'all'}
    <EmptyState title="No torrents here" icon="filter" level={3}>
      No archived torrent matches “{archiveFilters.find((f) => f.value === filter)?.label}”.
      {#snippet actions()}<Button onclick={() => choose('all')}>Show all</Button>{/snippet}
    </EmptyState>
  {:else if empty}{@render empty()}
  {:else}
    <EmptyState title="No torrents archived yet" icon="link" level={3}>lootarr stores the magnet of every torrent in a supported client on its next sync.</EmptyState>
  {/if}
{/snippet}

<DataTable {rows} {columns} rowKey={(r) => String(r.id)} label="Torrent archive" noun="torrent" {cell} expand={detail} bind:expanded {onexpandchange}
  {rowActions} {onaction} {toolbar} {loading} {error} {errorCode} {onretry} {hasMore} {loadingMore} {onloadmore} {height} empty={emptyState} />

<style>
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: var(--weight-medium); min-width: 0; }
  .nm { display: flex; align-items: center; gap: var(--space-1-5); min-width: 0; }
  .chips { display: flex; flex-wrap: wrap; gap: var(--space-1-5); }
  .detail { display: grid; gap: var(--space-3); padding: var(--space-2) 0; min-width: 0; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1-5); max-width: 100%; min-width: 0; }
  .loading, .off { color: var(--ink-muted); font-size: var(--text-sm); }
  .hint { display: inline-flex; color: var(--ink-muted); border-radius: var(--radius-xs); }
</style>
