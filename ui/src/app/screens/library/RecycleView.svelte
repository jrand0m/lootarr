<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Library › Recycle area (presentation): files the upgrade and delete rules moved aside, with why,
  how big, since when and until when. Restore puts a file back as its item's current file (after a
  confirm when that recycles the file in its place); Purge deletes the selected files after a
  confirm. Data and actions come in as props so the screen and its story share it.
-->
<script lang="ts">
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Countdown from '../../../lib/components/atoms/Countdown/Countdown.svelte';
  import MediaKindIcon from '../../../lib/components/atoms/MediaKindIcon/MediaKindIcon.svelte';
  import Quantity from '../../../lib/components/atoms/Quantity/Quantity.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import type { Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import { emptyFilter, type FilterFacet, type FilterState } from '../../../lib/filters/url';
  import { vocabulary } from '../../../lib/status/vocabulary';
  import { formatAbsolute } from '../../../lib/format/time';
  import type { RecycledFile, RecycleSummary } from '../../api/types';
  import { applyList } from '../../list';
  import { itemHref } from '../../unmapped';
  import { expiryText, fileName, itemLabel, keptBanner, purgeConfirm, reasonLabel, recycleActions, summaryLine } from '../../recycle';

  interface Props {
    rows: RecycledFile[];
    summary?: RecycleSummary;
    loading?: boolean;
    error?: string;
    errorCode?: string;
    onretry?: () => void;
    hasMore?: boolean;
    loadingMore?: boolean;
    onloadmore?: () => void;
    /** When the rows on screen were loaded, while a refetch failed. */
    staleSince?: Date;
    /** The live connection is down: actions wait for it. */
    offline?: boolean;
    selected?: string[];
    /** Rows whose restore asks to recycle the file in its place (stories open it). */
    restoring?: RecycledFile;
    /** Rows a purge waits to confirm (stories open it). */
    purging?: RecycledFile[];
    busy?: boolean;
    /** Restores one file; answers 'occupied' when a file stands in its place. */
    onrestore?: (row: RecycledFile, replace: boolean) => Promise<'occupied' | void>;
    onpurge?: (rows: RecycledFile[]) => void;
    /** Fixed "now" for stories. */
    now?: Date;
  }
  let {
    rows, summary, loading = false, error, errorCode, onretry, hasMore = false, loadingMore = false, onloadmore, staleSince, offline = false,
    selected = $bindable([]), restoring = $bindable(), purging = $bindable(), busy = false, onrestore, onpurge, now,
  }: Props = $props();

  const clock = $derived(now ?? new Date());
  const keptText = $derived(keptBanner(summary));
  let filter = $state<FilterState>(emptyFilter());
  const options = (family: 'recycleReason' | 'fileAvailability') =>
    Object.entries(vocabulary[family]).map(([value, e]) => ({ value, label: e.label }));
  const facets: FilterFacet[] = [
    { id: 'reason', label: 'Reason', options: options('recycleReason') },
    { id: 'kind', label: 'Kind', options: [{ value: 'movie', label: 'Movies' }, { value: 'tv', label: 'TV' }, { value: 'music', label: 'Music' }] },
    { id: 'availability', label: 'Availability', options: options('fileAvailability') },
  ];
  const shown = $derived(applyList(rows, filter, undefined, {
    text: (r) => `${r.originalPath} ${itemLabel(r)}`,
    facets: { reason: (r) => r.reason, kind: (r) => r.kind, availability: (r) => r.availability },
  }));
  const picked = $derived(rows.filter((r) => selected.includes(String(r.id))));
  let restoreOpen = $state(false);
  let purgeOpen = $state(false);
  $effect(() => { if (restoring) restoreOpen = true; });
  $effect(() => { if (purging?.length) purgeOpen = true; });

  async function restore(row: RecycledFile) {
    if (row.occupied) {
      restoring = row;
      return;
    }
    if ((await onrestore?.(row, false)) === 'occupied') restoring = row;
  }
  function onaction(id: string, row: RecycledFile) {
    if (id === 'restore') void restore(row);
    else purging = [row];
  }
  const actionsOf = (r: RecycledFile) => recycleActions(r).map((a) => ({ ...a, disabled: a.disabled || offline }));

  const columns: Column<RecycledFile>[] = [
    { id: 'path', label: 'Original path', value: (r) => r.originalPath, phone: 'title' },
    { id: 'item', label: 'Item', width: '11rem', value: itemLabel, phone: 'meta' },
    { id: 'reason', label: 'Reason', width: '12rem', value: (r) => reasonLabel(r.reason), phone: 'hidden' },
    { id: 'size', label: 'Size', width: '6rem', align: 'end', value: (r) => r.size, phone: 'hidden', priority: -1 },
    { id: 'at', label: 'Recycled', width: '7rem', value: (r) => r.recycledAt, phone: 'hidden', priority: -1 },
    { id: 'expiry', label: 'Expires', width: '11rem', value: (r) => expiryText(r, summary, clock), phone: 'trailing' },
    { id: 'availability', label: 'Availability', width: '11rem', value: (r) => r.availability, phone: 'hidden' },
  ];
</script>

{#snippet cell(r: RecycledFile, c: Column<RecycledFile>)}
  {#if c.id === 'path'}<span class="path" title={r.originalPath}><span class="name">{fileName(r.originalPath)}</span><span class="dir">{r.originalPath}</span></span>
  {:else if c.id === 'item'}
    <span class="item"><MediaKindIcon kind={r.kind} />
      {#if r.items?.length === 1 && itemHref(r.items[0].ref)}<a href={itemHref(r.items[0].ref)}>{itemLabel(r)}</a>{:else}<span>{itemLabel(r)}</span>{/if}
    </span>
  {:else if c.id === 'reason'}<StatusBadge family="recycleReason" value={r.reason} size="sm" appearance="plain" />
  {:else if c.id === 'size'}<Quantity kind="bytes" value={r.size} />
  {:else if c.id === 'at'}<Timestamp value={r.recycledAt} now={clock} />
  {:else if c.id === 'expiry'}
    {#if !r.kept && r.expiresAt}<Countdown to={r.expiresAt} action="Purged" now={now?.getTime()} />{:else}<span class="kept">{expiryText(r, summary, clock)}</span>{/if}
  {:else if c.id === 'availability'}<StatusBadge family="fileAvailability" value={r.availability} size="sm" appearance="plain" />
  {:else}{c.value?.(r)}{/if}
{/snippet}

<ListPage title="Recycle area" description={summaryLine(summary)} {facets} bind:filter bind:selected syncUrl
  searchLabel="Filter the recycle area" placeholder="Filter by path or item" rows={shown} {columns} rowKey={(r) => String(r.id)} {cell} selectable noun="file"
  total={summary?.count} {loading} {error} {errorCode} {onretry} {hasMore} {loadingMore} {onloadmore} rowActions={actionsOf} {onaction}>
  {#snippet banner()}
    {#if staleSince}
      <Banner preset="stale" title="Showing data from {formatAbsolute(staleSince)}">Reloading failed; the list refreshes once lootarr answers again.</Banner>
    {/if}
    {#if keptText}<Banner tone="info" icon="clock" title="Files are kept">{keptText}</Banner>{/if}
  {/snippet}
  {#snippet bulkActions(keys)}
    <Button size="sm" icon="undo" disabled={offline || busy} onclick={() => picked.filter((r) => r.restorable).forEach((r) => void restore(r))}>Restore {keys.length}</Button>
    <Button size="sm" icon="trash" variant="danger" disabled={offline || busy} onclick={() => (purging = picked)}>Purge {keys.length}</Button>
  {/snippet}
  {#snippet empty()}
    <EmptyState title="The recycle area is empty." icon="check-circle" level={2}>
      Files replaced by an upgrade or left by a deleted item wait here, so you can get them back.
    </EmptyState>
  {/snippet}
</ListPage>

<ConfirmDialog bind:open={restoreOpen} title="Restore {restoring ? fileName(restoring.originalPath) : 'this file'}?" confirmLabel="Restore" variant="primary"
  consequences={['The file goes back to its original place as the current file of its item.', 'The file there now moves to the recycle area.']}
  undoable="You can restore the other file from the recycle area." loading={busy}
  onconfirm={() => { const r = restoring; restoreOpen = false; restoring = undefined; if (r) void onrestore?.(r, true); }}
  oncancel={() => { restoreOpen = false; restoring = undefined; }} />

<ConfirmDialog bind:open={purgeOpen} title={purgeConfirm(purging ?? [])} confirmLabel="Purge now" undoable={false} loading={busy}
  consequences={['The selected files are deleted from disk.']}
  onconfirm={() => { const list = purging ?? []; purgeOpen = false; purging = undefined; selected = []; onpurge?.(list); }}
  oncancel={() => { purgeOpen = false; purging = undefined; }} />

<style>
  .path { display: flex; flex-direction: column; min-width: 0; }
  .name, .dir { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .dir { font-family: var(--font-mono); font-size: var(--text-xs); color: var(--ink-muted); }
  .item { display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
  .item a, .item span { color: var(--ink); text-decoration: none; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .item a:hover { text-decoration: underline; }
  .kept { color: var(--ink-muted); }
</style>
