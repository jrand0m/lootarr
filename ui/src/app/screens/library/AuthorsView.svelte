<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Library › Books (view): authors as a table with per-format progress, filters and sort in the
  URL, selection with a mass editor, and the shadow banner while books run in shadow mode.
  Data and actions come from the routed screen or a story.
-->
<script lang="ts">
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Progress from '../../../lib/components/atoms/Progress/Progress.svelte';
  import Quantity from '../../../lib/components/atoms/Quantity/Quantity.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import EnumField from '../../../lib/components/molecules/EnumField/EnumField.svelte';
  import MonitorToggle from '../../../lib/components/molecules/MonitorToggle/MonitorToggle.svelte';
  import Drawer from '../../../lib/components/organisms/Drawer/Drawer.svelte';
  import type { Column, SortState } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import { emptyFilter, type FilterFacet, type FilterState } from '../../../lib/filters/url';
  import type { BookAuthorRow, BookProfiles } from '../../api/types';
  import { applyList } from '../../list';
  import { authorRatio, authorSummary, formats } from '../../books';
  import { count } from '../../tv';

  /** A mass edit: only the fields set change. */
  export interface MassEdit { ebookProfile?: string; audiobookProfile?: string; metadataProfile?: string; monitored?: boolean }

  interface Props {
    rows: BookAuthorRow[];
    profiles?: BookProfiles;
    loading?: boolean;
    error?: { message: string; label: string };
    shadow?: boolean;
    selected?: string[];
    /** Story state: the mass editor open. */
    editing?: boolean;
    syncUrl?: boolean;
    onretry?: () => void;
    onaction?: (action: string, a: BookAuthorRow) => void;
    onmonitor?: (a: BookAuthorRow, on: boolean) => void;
    onsearch?: (ids: number[]) => void;
    onmassedit?: (ids: number[], edit: MassEdit) => Promise<void> | void;
  }
  let { rows: rowsAll, profiles, loading = false, error, shadow = false, selected = $bindable([]), editing = false, syncUrl = false,
    onretry, onaction, onmonitor, onsearch, onmassedit }: Props = $props();

  let filter = $state<FilterState>(emptyFilter());
  let sort = $state<SortState | undefined>({ column: 'name', direction: 'asc' });

  const nameOf = (list: { key: string; name: string }[] | undefined, key: string) => list?.find((p) => p.key === key)?.name ?? key;
  const facets = $derived<FilterFacet[]>([
    { id: 'monitored', label: 'Monitoring', multiple: false, options: [{ value: 'yes', label: 'Monitored' }, { value: 'no', label: 'Unmonitored' }] },
    { id: 'format', label: 'Format', options: formats.map((f) => ({ value: f, label: f === 'ebook' ? 'Ebooks wanted' : 'Audiobooks wanted' })) },
    { id: 'metadata', label: 'Metadata profile', options: (profiles?.metadata ?? []).map((p) => ({ value: p.key, label: p.name })) },
  ]);
  const rows = $derived(applyList(rowsAll, filter, sort, {
    text: (a) => `${a.name} ${a.sortName}`,
    facets: { monitored: (a) => (a.monitored ? 'yes' : 'no'), format: (a) => formats.filter((f) => a[f].wanted), metadata: (a) => a.metadataProfile },
    sortKeys: { name: (a) => a.sortName || a.name, books: authorRatio, size: (a) => a.sizeBytes },
  }));

  const columns: Column<BookAuthorRow>[] = [
    { id: 'monitored', label: 'Monitored', width: '3rem', hideLabel: true, phone: 'hidden' },
    { id: 'name', label: 'Author', sortable: true, value: (r) => r.name, phone: 'title' },
    { id: 'metadata', label: 'Metadata', width: '9rem', phone: 'hidden', value: (r) => nameOf(profiles?.metadata, r.metadataProfile) },
    { id: 'books', label: 'Books', width: '14rem', sortable: true, phone: 'trailing', value: authorSummary },
    { id: 'size', label: 'Size', width: '6rem', align: 'end', sortable: true, phone: 'hidden', value: (r) => r.sizeBytes },
  ];

  // svelte-ignore state_referenced_locally
  let editOpen = $state(editing);
  let edit = $state<Record<string, string>>({ ebookProfile: '', audiobookProfile: '', metadataProfile: '', monitored: '' });
  let saving = $state(false);
  const keep = { value: '', label: 'Keep as is' };
  async function applyEdit() {
    const e: MassEdit = {};
    if (edit.ebookProfile) e.ebookProfile = edit.ebookProfile;
    if (edit.audiobookProfile) e.audiobookProfile = edit.audiobookProfile;
    if (edit.metadataProfile) e.metadataProfile = edit.metadataProfile;
    if (edit.monitored) e.monitored = edit.monitored === 'yes';
    saving = true;
    try {
      await onmassedit?.(selected.map(Number), e);
      editOpen = false;
      selected = [];
    } finally {
      saving = false;
    }
  }

  const wanted = $derived(rowsAll.reduce((n, a) => n + a.ebook.have + a.audiobook.have, 0));
  const description = $derived(rowsAll.length ? `${count(rowsAll.length, 'author')} · ${count(wanted, 'book')} on disk` : undefined);
</script>

{#snippet cell(r: BookAuthorRow, c: Column<BookAuthorRow>)}
  {#if c.id === 'monitored'}<MonitorToggle item={r.name} state={r.monitored ? 'monitored' : 'unmonitored'} size="sm" onchange={(s) => onmonitor?.(r, s === 'monitored')} />
  {:else if c.id === 'name'}<a class="title" href="#/library/books/{r.id}">{r.name}</a>
  {:else if c.id === 'books'}
    <span class="books">
      {#each formats.filter((f) => r[f].wanted) as f (f)}
        <Progress label="{f === 'ebook' ? 'Ebooks' : 'Audiobooks'} of {r.name} on disk" done={r[f].have} total={r[f].wanted} size="sm" showValue
          tone={r[f].have >= r[f].wanted ? 'ok' : 'warn'} />
      {:else}<span class="none">Nothing wanted</span>{/each}
    </span>
  {:else if c.id === 'size'}{#if r.sizeBytes}<Quantity kind="bytes" value={r.sizeBytes} />{:else}—{/if}
  {:else}{c.value?.(r)}{/if}
{/snippet}

{#snippet emptyLibrary()}
  <EmptyState title="No authors yet" icon="book" level={2}>
    Add an author to follow their works, or add a single book by title or ISBN; lootarr fetches the ebooks and audiobooks you want.
    {#snippet actions()}
      <Button icon="plus" href="#/library/books/add?mode=book">Add book</Button>
      <Button variant="primary" icon="plus" href="#/library/books/add">Add author</Button>
    {/snippet}
  </EmptyState>
{/snippet}

{#snippet banner()}
  {#if shadow}
    <Banner preset="shadow">Books run in shadow mode: searches show what would be grabbed, and nothing is downloaded or imported.</Banner>
  {/if}
{/snippet}

<ListPage title="Books" {description} {facets} bind:filter bind:sort bind:selected {syncUrl} searchLabel="Filter authors" placeholder="Filter by name"
  summary={rows.length === rowsAll.length ? count(rowsAll.length, 'author') : `${rows.length} of ${count(rowsAll.length, 'author')}`}
  {rows} {columns} rowKey={(r) => String(r.id)} {cell} selectable noun="author" nounPlural="authors" total={rowsAll.length} {banner}
  loading={loading && !rowsAll.length} error={error?.message} errorCode={error?.label} {onretry}
  onopen={(r) => onaction?.('open', r)} empty={emptyLibrary} {onaction}
  rowActions={() => [
    { id: 'open', label: 'Open', icon: 'arrow-right' },
    { id: 'search', label: 'Search wanted books', icon: 'search' },
    { id: 'delete', label: 'Delete…', icon: 'trash', danger: true, group: 'd' },
  ]}>
  {#snippet actions()}
    <Button icon="plus" href="#/library/books/add?mode=book">Add book</Button>
    <Button variant="primary" icon="plus" href="#/library/books/add">Add author</Button>
  {/snippet}
  {#snippet bulkActions(keys)}
    <Button size="sm" icon="pencil" onclick={() => (editOpen = true)}>Edit {keys.length}</Button>
    <Button size="sm" variant="primary" icon="search" onclick={() => { onsearch?.(keys.map(Number)); selected = []; }}>Search {keys.length}</Button>
  {/snippet}
</ListPage>

<Drawer bind:open={editOpen} title="Edit {count(selected.length, 'author')}" subtitle="Only the fields you change are applied" size="sm">
  <div class="edit">
    <EnumField label="Ebook profile" bind:value={edit.ebookProfile} options={[keep, ...(profiles?.ebook ?? []).map((p) => ({ value: p.key, label: p.name }))]} />
    <EnumField label="Audiobook profile" bind:value={edit.audiobookProfile} options={[keep, ...(profiles?.audiobook ?? []).map((p) => ({ value: p.key, label: p.name }))]} />
    <EnumField label="Metadata profile" bind:value={edit.metadataProfile} options={[keep, ...(profiles?.metadata ?? []).map((p) => ({ value: p.key, label: p.name }))]} />
    <EnumField label="Monitoring" bind:value={edit.monitored} options={[keep, { value: 'yes', label: 'Monitored' }, { value: 'no', label: 'Unmonitored' }]} />
  </div>
  {#snippet footer()}
    <Button onclick={() => (editOpen = false)}>Cancel</Button>
    <Button variant="primary" loading={saving} disabled={saving || !selected.length} onclick={applyEdit}>Apply to {count(selected.length, 'author')}</Button>
  {/snippet}
</Drawer>

<style>
  .title { color: var(--ink); text-decoration: none; font-weight: var(--weight-medium); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; display: block; }
  .title:hover { text-decoration: underline; }
  .books { display: grid; gap: var(--space-1); }
  .none { color: var(--ink-muted); font-size: var(--text-sm); }
  .edit { display: grid; gap: var(--space-4); }
</style>
