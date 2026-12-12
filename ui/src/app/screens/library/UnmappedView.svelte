<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Library › Unmapped files (presentation): media files in root folders that no item holds, grouped
  by folder, each with the item lootarr suggests and how sure it is. Adopt links the selected files
  where they lie; Ignore hides them from later scans. Data and actions come in as props so the
  screen and its story share it.
-->
<script lang="ts" module>
  import type { ItemRef } from '../../api/types';
  /** The target the user picked by hand for an entry. */
  export interface Pick { label: string; items: ItemRef[] }
</script>

<script lang="ts">
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import MediaKindIcon from '../../../lib/components/atoms/MediaKindIcon/MediaKindIcon.svelte';
  import Progress from '../../../lib/components/atoms/Progress/Progress.svelte';
  import Quantity from '../../../lib/components/atoms/Quantity/Quantity.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import MatchSuggestion from '../../../lib/components/molecules/MatchSuggestion/MatchSuggestion.svelte';
  import SegmentedControl from '../../../lib/components/molecules/SegmentedControl/SegmentedControl.svelte';
  import type { PickerOption, PickerSearch } from '../../../lib/components/molecules/AsyncPicker/AsyncPicker.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import type { Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import { emptyFilter, type FilterFacet, type FilterState } from '../../../lib/filters/url';
  import { formatAbsolute } from '../../../lib/format/time';
  import type { MediaKind } from '../../../lib/tokens';
  import type { UnmappedEntry, UnmappedSummary } from '../../api/types';
  import { applyList } from '../../list';
  import { fileName } from '../../recycle';
  import { candidate, confidenceOf, confidenceOptions, describeList, emptyCopy, groupRows, occupiedConfirm, parseRefs, type UnmappedRow } from '../../unmapped';

  interface Props {
    rows: UnmappedEntry[];
    summary?: UnmappedSummary;
    loading?: boolean;
    error?: string;
    errorCode?: string;
    onretry?: () => void;
    hasMore?: boolean;
    loadingMore?: boolean;
    onloadmore?: () => void;
    staleSince?: Date;
    offline?: boolean;
    /** Listed files or the ignored ones. */
    show?: 'listed' | 'ignored';
    onshow?: (show: 'listed' | 'ignored') => void;
    scanning?: boolean;
    onscan?: () => void;
    /** A bulk action in progress. */
    progress?: { label: string; done: number; total: number };
    /** Kinds in shadow mode: adopting only records what it would do. */
    shadowKinds?: MediaKind[];
    selected?: string[];
    picks?: Record<number, Pick>;
    /** Files whose items already have one, waiting for the replace confirm. */
    occupied?: number;
    search?: (entry: UnmappedEntry) => PickerSearch;
    onadopt?: (entries: { id: number; items?: ItemRef[] }[], replace: boolean) => void;
    onreplace?: () => void;
    onignore?: (ids: number[], ignored: boolean) => void;
    now?: Date;
  }
  let {
    rows, summary, loading = false, error, errorCode, onretry, hasMore = false, loadingMore = false, onloadmore, staleSince, offline = false,
    show = $bindable('listed'), onshow, scanning = false, onscan, progress, shadowKinds = [], selected = $bindable([]), picks = $bindable({}),
    occupied = $bindable(0), search = () => async () => [], onadopt, onreplace, onignore, now,
  }: Props = $props();

  const clock = $derived(now ?? new Date());
  const ignoredView = $derived(show === 'ignored');
  let filter = $state<FilterState>(emptyFilter());
  const facets = $derived<FilterFacet[]>([
    { id: 'root', label: 'Root folder', options: (summary?.roots ?? []).map((r) => ({ value: r.path, label: r.path, count: r.count })) },
    { id: 'kind', label: 'Kind', options: [{ value: 'movie', label: 'Movies' }, { value: 'tv', label: 'TV' }, { value: 'music', label: 'Music' }] },
    { id: 'confidence', label: 'Confidence', options: confidenceOptions(summary) },
  ]);
  const shown = $derived(groupRows(applyList(rows, filter, undefined, {
    text: (r) => `${r.path} ${r.suggestions?.[0]?.label ?? ''}`,
    facets: { root: (r) => r.root, kind: (r) => r.kind, confidence: confidenceOf },
  })));
  const unavailable = $derived((summary?.roots ?? []).filter((r) => !r.available));
  const emptyText = $derived(emptyCopy(summary));
  const picked = $derived(rows.filter((r) => selected.includes(String(r.id))));
  const shadow = (k: MediaKind) => shadowKinds.includes(k);
  const allShadow = $derived(picked.length > 0 && picked.every((r) => shadow(r.kind)));
  const idle = $derived(!offline && !progress);
  let replaceOpen = $state(false);
  $effect(() => { if (occupied > 0) replaceOpen = true; });

  function choose(r: UnmappedEntry, o: PickerOption) {
    picks = { ...picks, [r.id]: { label: o.label, items: parseRefs(o.value) } };
  }
  function adopt(list: UnmappedEntry[]) {
    onadopt?.(list.map((r) => (picks[r.id] ? { id: r.id, items: picks[r.id].items } : { id: r.id })), false);
    selected = [];
  }
  function ignore(list: UnmappedEntry[]) {
    onignore?.(list.map((r) => r.id), !ignoredView);
    selected = [];
  }
  const suggestionOf = (r: UnmappedRow) => {
    const own = picks[r.id];
    if (own) return { label: own.label, kind: r.kind, confidence: 'none' as const };
    return r.suggestions?.[0] ? candidate(r.suggestions[0], r.kind) : undefined;
  };
  const rowActions = (r: UnmappedRow) => ignoredView
    ? [{ id: 'unignore', label: 'Stop ignoring', icon: 'eye' as const, disabled: !idle }]
    : [
        { id: 'adopt', label: shadow(r.kind) ? 'Would adopt' : 'Adopt', icon: 'link' as const, disabled: !idle || !r.available || (!r.suggestions?.length && !picks[r.id]) },
        { id: 'ignore', label: 'Ignore', icon: 'eye-off' as const, disabled: !idle },
      ];
  const onaction = (id: string, r: UnmappedRow) => (id === 'adopt' ? adopt([r]) : ignore([r]));

  const columns: Column<UnmappedRow>[] = [
    { id: 'name', label: 'File', value: (r) => fileName(r.path), phone: 'title' },
    { id: 'suggestion', label: 'Suggestion', width: '22rem', value: (r) => r.suggestions?.[0]?.label ?? 'No match', phone: 'meta' },
    { id: 'size', label: 'Size', width: '6rem', align: 'end', value: (r) => r.size, phone: 'trailing' },
    { id: 'modified', label: 'Modified', width: '7rem', value: (r) => r.modifiedAt, phone: 'hidden', priority: -1 },
    { id: 'first', label: 'First seen', width: '7rem', value: (r) => r.firstSeen, phone: 'hidden', priority: -2 },
    { id: 'kind', label: 'Kind', width: '4rem', value: (r) => r.kind, phone: 'hidden', hideLabel: true },
  ];
</script>

{#snippet cell(r: UnmappedRow, c: Column<UnmappedRow>)}
  {#if c.id === 'name'}
    <span class="file">
      {#if r.groupStart}<span class="group" title={r.group}>{r.group} · {r.groupSize} {r.groupSize === 1 ? 'file' : 'files'}</span>{/if}
      <span class="name" title={r.path}>{fileName(r.path)}</span>
      {#if !r.available}<StatusBadge family="fileAvailability" value="unavailable" size="sm" appearance="plain" />{/if}
    </span>
  {:else if c.id === 'suggestion'}
    <MatchSuggestion suggestion={suggestionOf(r)} alternatives={Math.max((r.suggestions?.length ?? 0) - 1, 0)} changed={!!picks[r.id]}
      readonly={ignoredView || !idle || !r.available} search={search(r)} onchange={(o) => choose(r, o)} />
  {:else if c.id === 'size'}<Quantity kind="bytes" value={r.size} />
  {:else if c.id === 'modified'}<Timestamp value={r.modifiedAt} now={clock} />
  {:else if c.id === 'first'}<Timestamp value={r.firstSeen} now={clock} />
  {:else if c.id === 'kind'}<MediaKindIcon kind={r.kind} />
  {:else}{c.value?.(r)}{/if}
{/snippet}

<ListPage title="Unmapped files" description={describeList(summary, clock)} {facets} bind:filter bind:selected syncUrl
  searchLabel="Filter unmapped files" placeholder="Filter by path or suggestion" rows={shown} {columns} rowKey={(r) => String(r.id)} {cell} selectable noun="file"
  total={ignoredView ? summary?.ignored : summary?.count} {loading} {error} {errorCode} {onretry} {hasMore} {loadingMore} {onloadmore} {rowActions} {onaction}>
  {#snippet actions()}
    <SegmentedControl label="Show" bind:value={show} onchange={(v) => onshow?.(v as 'listed' | 'ignored')} size="sm"
      options={[{ value: 'listed', label: 'Listed' }, { value: 'ignored', label: `Ignored${summary ? ` (${summary.ignored})` : ''}` }]} />
    <Button size="sm" icon="refresh" loading={scanning} disabled={scanning || offline} onclick={() => onscan?.()}>{scanning ? 'Scanning…' : 'Scan now'}</Button>
  {/snippet}
  {#snippet banner()}
    {#if staleSince}
      <Banner preset="stale" title="Showing data from {formatAbsolute(staleSince)}">Reloading failed; the list refreshes once lootarr answers again.</Banner>
    {/if}
    {#each unavailable as r (r.path)}
      <Banner tone="warn" icon="alert-triangle" title="{r.path} is unavailable">Its {r.count} {r.count === 1 ? 'file stays' : 'files stay'} listed and can be adopted once the folder is back.</Banner>
    {/each}
    {#if progress}<Progress label={progress.label} done={progress.done} total={progress.total} showValue />{/if}
  {/snippet}
  {#snippet bulkActions(keys)}
    {#if ignoredView}
      <Button size="sm" icon="eye" disabled={!idle} onclick={() => ignore(picked)}>Stop ignoring {keys.length}</Button>
    {:else}
      <Button size="sm" icon="link" variant="primary" disabled={!idle} onclick={() => adopt(picked)}>{allShadow ? 'Would adopt' : 'Adopt'} {keys.length}</Button>
      <Button size="sm" icon="eye-off" disabled={!idle} onclick={() => ignore(picked)}>Ignore {keys.length}</Button>
    {/if}
  {/snippet}
  {#snippet empty()}
    {#if ignoredView}
      <EmptyState title="No ignored files" icon="eye" level={2}>Files you ignore stay out of the list and out of later scans.</EmptyState>
    {:else}
      <EmptyState title={emptyText.title} icon={summary?.lastScan ? 'check-circle' : 'search'} level={2}>
        {emptyText.body}
        {#if !summary?.lastScan}<div class="scan"><Button icon="refresh" loading={scanning} disabled={scanning || offline} onclick={() => onscan?.()}>Scan now</Button></div>{/if}
      </EmptyState>
    {/if}
  {/snippet}
</ListPage>

<ConfirmDialog bind:open={replaceOpen} title="Replace the current files?" confirmLabel="Adopt and replace" variant="primary"
  consequences={[occupiedConfirm(occupied)]} undoable="You can restore the replaced files from the recycle area."
  onconfirm={() => { replaceOpen = false; occupied = 0; onreplace?.(); }} oncancel={() => { replaceOpen = false; occupied = 0; }} />

<style>
  .file { display: flex; flex-direction: column; min-width: 0; gap: var(--space-0-5); }
  .group { font-family: var(--font-mono); font-size: var(--text-xs); color: var(--ink-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .scan { margin-top: var(--space-3); }
</style>
