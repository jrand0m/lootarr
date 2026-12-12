<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Library › Books › work (view): one tab per format with its status, files in part order and
  searches; an editions tab with the known editions and a local edition form. The interactive
  search drawer comes from the caller.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import DetailPage from '../../../lib/components/templates/DetailPage/DetailPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import EnumField from '../../../lib/components/molecules/EnumField/EnumField.svelte';
  import MonitorToggle from '../../../lib/components/molecules/MonitorToggle/MonitorToggle.svelte';
  import NumberField from '../../../lib/components/molecules/NumberField/NumberField.svelte';
  import PropertyList from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import TextField from '../../../lib/components/molecules/TextField/TextField.svelte';
  import DataTable, { type Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import Drawer from '../../../lib/components/organisms/Drawer/Drawer.svelte';
  import { formatBytes } from '../../../lib/format/quantity';
  import type { BookEdition, BookFileView, BookUnitView, BookWorkDetail } from '../../api/types';
  import { formatLabel, partLabel, unitItemStatus, unitSummary } from '../../books';
  import { duration } from '../../music';

  /** A local edition the owner enters. */
  export interface EditionInput { format: string; isbn: string; language: string; publisher: string; pages: number | null; durationSec: number | null; narrator: string }

  interface Props {
    detail?: BookWorkDetail;
    loading?: boolean;
    error?: { message: string; label: string };
    /** Story state: the tab shown first. */
    tab?: string;
    /** Story state: the local edition form open, with these errors. */
    adding?: boolean;
    addErrors?: Record<string, string>;
    searching?: boolean;
    onretry?: () => void;
    onunit?: (u: BookUnitView, on: boolean) => void;
    onsearch?: (u: BookUnitView) => void;
    oninteractive?: (u: BookUnitView) => void;
    /** Resolves with field errors, or nothing when the edition was added. */
    onaddedition?: (e: EditionInput) => Promise<Record<string, string> | void>;
    /** Other works of the author this one can be merged into. */
    mergeTargets?: { value: string; label: string }[];
    /** Story state: the merge form open. */
    merging?: boolean;
    /** Asks for the merge targets when the merge form opens. */
    onmergeopen?: () => void;
    /** Resolves with an error message, or nothing when the work was merged. */
    onmerge?: (into: number) => Promise<string | void>;
    drawer?: Snippet;
  }
  let { detail, loading = false, error, tab = $bindable(''), adding = false, addErrors = {}, searching = false,
    onretry, onunit, onsearch, oninteractive, onaddedition, mergeTargets = [], merging = false, onmergeopen, onmerge, drawer }: Props = $props();

  const w = $derived(detail?.work);
  const tabs = $derived([
    ...(detail?.units ?? []).map((u) => ({ id: u.format, label: formatLabel[u.format], count: u.files?.length || undefined })),
    { id: 'editions', label: 'Editions', count: detail?.editions.length || undefined },
  ]);
  $effect(() => { if (!tab && tabs.length) tab = tabs[0].id; });

  const entity = $derived({
    title: w?.title ?? 'Work', kind: 'book' as const, art: detail?.coverUrl ?? null,
    meta: [detail?.author.name, w?.firstYear || '', w?.series ? `${w.series}${w.seriesPosition ? ` #${w.seriesPosition}` : ''}` : ''].filter(Boolean).join(' · '),
    back: detail ? { href: `#/library/books/${detail.author.id}`, label: detail.author.name } : { href: '#/library/books', label: 'Books' },
    status: (detail?.units ?? []).map((u) => ({ family: 'item' as const, value: unitItemStatus(u), detail: unitSummary(u) })),
    facts: w ? [
      { label: 'Pages', value: w.pages ? String(w.pages) : '—' },
      { label: 'Languages', value: w.languages?.join(', ') || '—' },
      { label: 'Source', value: w.local ? 'Added by hand' : `Open Library ${w.olId}` },
    ] : [],
  });

  const fileColumns = (u: BookUnitView): Column<BookFileView>[] => [
    { id: 'part', label: 'Part', width: '9rem', phone: 'meta', value: (f) => partLabel(f.part, u.files?.length ?? 1) },
    { id: 'path', label: 'File', phone: 'title', value: (f) => f.path.split('/').pop() ?? f.path },
    { id: 'size', label: 'Size', width: '6rem', align: 'end', phone: 'trailing', value: (f) => formatBytes(f.size) },
  ];
  const editionColumns: Column<BookEdition>[] = [
    { id: 'format', label: 'Format', width: '7rem', phone: 'meta', value: (e) => (e.format ? formatLabel[e.format] : 'Print') },
    { id: 'id', label: 'ISBN or ASIN', width: '10rem', phone: 'title', value: (e) => e.isbn13 || e.isbn10 || e.asin || (e.local ? 'local' : e.olId) },
    { id: 'publisher', label: 'Publisher', phone: 'hidden', value: (e) => [e.publisher, e.language].filter(Boolean).join(' · ') },
    { id: 'length', label: 'Length', width: '8rem', phone: 'trailing', value: (e) => (e.durationSec ? duration(e.durationSec) : e.pages ? `${e.pages} pages` : '—') },
    { id: 'narrator', label: 'Narrator', width: '9rem', phone: 'hidden', value: (e) => e.narrator ?? '' },
  ];

  // svelte-ignore state_referenced_locally
  let formOpen = $state(adding);
  // svelte-ignore state_referenced_locally
  let formErrors = $state<Record<string, string>>(addErrors);
  let form = $state<EditionInput>({ format: 'ebook', isbn: '', language: '', publisher: '', pages: 0, durationSec: 0, narrator: '' });
  let saving = $state(false);
  // svelte-ignore state_referenced_locally
  let mergeOpen = $state(merging);
  let mergeInto = $state('');
  let mergeError = $state('');
  function openMerge() {
    mergeOpen = true;
    mergeError = '';
    onmergeopen?.();
  }
  async function merge() {
    if (!mergeInto) {
      mergeError = 'Pick the work to keep.';
      return;
    }
    saving = true;
    try {
      const err = await onmerge?.(Number(mergeInto));
      mergeError = err ?? '';
      if (!err) mergeOpen = false;
    } finally {
      saving = false;
    }
  }
  async function addEdition() {
    saving = true;
    try {
      const errs = await onaddedition?.(form);
      formErrors = errs ?? {};
      if (!errs) formOpen = false;
    } finally {
      saving = false;
    }
  }
</script>

{#snippet banner()}
  {#if detail?.stale}
    <Banner preset="stale">Open Library is not answering, so this shows the editions lootarr saved earlier. They refresh once it answers again.</Banner>
  {/if}
{/snippet}

{#snippet unitTab(u: BookUnitView)}
  <div class="unit">
    <div class="bar">
      <MonitorToggle item="{w?.title ?? ''} {u.format}" appearance="labelled" state={u.wanted ? 'monitored' : 'unmonitored'} onchange={(s) => onunit?.(u, s === 'monitored')} />
      <StatusBadge family="item" value={unitItemStatus(u)} detail={unitSummary(u)} />
      <span class="grow"></span>
      <Button icon="search" loading={searching} disabled={searching || !u.wanted} onclick={() => onsearch?.(u)}>Search now</Button>
      <Button variant="primary" icon="list" onclick={() => oninteractive?.(u)}>Interactive search</Button>
    </div>
    {#if u.files?.length}
      <DataTable label="{formatLabel[u.format]} files" rows={u.files} columns={fileColumns(u)} rowKey={(f) => String(f.fileId)} noun="file"
        height="min(36rem, calc({Math.max(u.files.length, 2)} * 2.75rem + 3rem))" />
    {:else}
      <EmptyState size="sm" title="No {u.format} file yet" icon={u.format === 'ebook' ? 'book' : 'music'} level={3}>
        {u.status === 'unreleased' ? 'It is searched once it is out.' : u.wanted ? 'lootarr searches for it on its own; search now or pick a release by hand.' : 'Want this format to have it searched.'}
      </EmptyState>
    {/if}
  </div>
{/snippet}

{#snippet body(id: string)}
  {#if !detail}
    <span></span>
  {:else if id === 'editions'}
    <div class="unit">
      <div class="bar"><span class="grow"></span><Button icon="plus" onclick={() => (formOpen = true)}>Add a local edition</Button></div>
      {#if detail.editions.length}
        <DataTable label="Editions of {w?.title}" rows={detail.editions} columns={editionColumns} rowKey={(e) => String(e.id)} noun="edition"
          height="min(30rem, calc({Math.max(detail.editions.length, 2)} * 2.75rem + 3rem))" />
      {:else}
        <EmptyState size="sm" title="Editions are not fetched yet" icon="refresh" level={3}>They are read from Open Library the first time a search or an import needs them.</EmptyState>
      {/if}
    </div>
  {:else}
    {@const u = detail.units.find((x) => x.format === id)}
    {#if u}{@render unitTab(u)}{/if}
  {/if}
{/snippet}

{#snippet aside()}
  {#if detail}
    <PropertyList label="Work" items={[
      { key: 'author', label: 'Author', value: detail.author.name, href: `#/library/books/${detail.author.id}` },
      { key: 'others', label: 'Also by', value: detail.work.otherAuthors?.join(', ') || '—' },
      { key: 'folder', label: 'Folder', value: detail.author.path, mono: true, copy: true },
    ]} />
    {#if onmerge}<Button icon="swap" onclick={openMerge}>Merge into another work</Button>{/if}
  {/if}
{/snippet}

{#snippet drawers()}
  {@render drawer?.()}
  <Drawer bind:open={mergeOpen} title="Merge {w?.title ?? 'this work'}" subtitle="Its formats, files and editions move to the work you keep" size="sm">
    <div class="form">
      <EnumField label="Work to keep" bind:value={mergeInto} error={mergeError} placeholder="Pick a work"
        options={mergeTargets} />
    </div>
    {#snippet footer()}
      <Button onclick={() => (mergeOpen = false)}>Cancel</Button>
      <Button variant="primary" loading={saving} disabled={saving} onclick={merge}>Merge</Button>
    {/snippet}
  </Drawer>
  <Drawer bind:open={formOpen} title="Add a local edition" subtitle="For an edition Open Library does not list" size="sm">
    <div class="form">
      <EnumField label="Format" bind:value={form.format} error={formErrors.format}
        options={[{ value: 'ebook', label: 'Ebook' }, { value: 'audiobook', label: 'Audiobook' }, { value: '', label: 'Print' }]} />
      <TextField label="ISBN" bind:value={form.isbn} error={formErrors.isbn} mono placeholder="978…" />
      <TextField label="Language" bind:value={form.language} error={formErrors.language} placeholder="eng" />
      <TextField label="Publisher" bind:value={form.publisher} error={formErrors.publisher} />
      {#if form.format === 'audiobook'}
        <NumberField label="Length" unit="seconds" bind:value={form.durationSec} error={formErrors.durationSec} min={0} />
        <TextField label="Narrator" bind:value={form.narrator} error={formErrors.narrator} />
      {:else}
        <NumberField label="Pages" bind:value={form.pages} error={formErrors.pages} min={0} />
      {/if}
    </div>
    {#snippet footer()}
      <Button onclick={() => (formOpen = false)}>Cancel</Button>
      <Button variant="primary" loading={saving} disabled={saving} onclick={addEdition}>Add edition</Button>
    {/snippet}
  </Drawer>
{/snippet}

<DetailPage {entity} {tabs} bind:tab {banner} children={body} {aside} drawer={drawers}
  loading={loading && !detail} error={error?.message} errorCode={error?.label} {onretry} />

<style>
  .unit { display: grid; gap: var(--space-4); }
  .bar { display: flex; align-items: center; gap: var(--space-2); flex-wrap: wrap; }
  .grow { flex: 1; }
  .form { display: grid; gap: var(--space-4); }
</style>
