<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Library › Books › author (view): works by year or by series, each with an ebook and an
  audiobook status and its own monitor toggle; refresh, search, rename preview and delete.
  Data and actions come from the routed screen or a story.
-->
<script lang="ts">
  import DetailPage from '../../../lib/components/templates/DetailPage/DetailPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import MonitorToggle, { type MonitorState } from '../../../lib/components/molecules/MonitorToggle/MonitorToggle.svelte';
  import SegmentedControl from '../../../lib/components/molecules/SegmentedControl/SegmentedControl.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import DataTable, { type Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import Drawer from '../../../lib/components/organisms/Drawer/Drawer.svelte';
  import MultiselectField from '../../../lib/components/molecules/MultiselectField/MultiselectField.svelte';
  import NumberField from '../../../lib/components/molecules/NumberField/NumberField.svelte';
  import TextField from '../../../lib/components/molecules/TextField/TextField.svelte';
  import type { BookAuthorDetail, BookFormat, BookRename, BookUnitView, BookWorkRow } from '../../api/types';
  import { formatLabel, formats, seriesGroups, unitItemStatus, unitSummary, workOrder } from '../../books';
  import { count } from '../../tv';

  /** A work the owner adds by hand. */
  export interface LocalWorkInput { title: string; firstYear: number | null; series: string; seriesPosition: string; formats: string[] }

  interface Props {
    detail?: BookAuthorDetail;
    loading?: boolean;
    error?: { message: string; label: string };
    /** Story state: the works grouped by series. */
    group?: 'year' | 'series';
    /** Story state: the delete confirmation open. */
    deleting?: boolean;
    /** The rename preview, when asked for. */
    renames?: BookRename[];
    searching?: boolean;
    onretry?: () => void;
    onmonitor?: (on: boolean) => void;
    onunit?: (u: BookUnitView, on: boolean) => void;
    onrefresh?: () => void;
    onsearch?: () => void;
    onsearchwork?: (w: BookWorkRow) => void;
    onrename?: () => void;
    ondelete?: (deleteFiles: boolean) => void;
    /** Story state: the local work form open, with these errors. */
    addingWork?: boolean;
    workErrors?: Record<string, string>;
    /** Resolves with field errors, or nothing when the work was added. */
    onaddwork?: (w: LocalWorkInput) => Promise<Record<string, string> | void>;
  }
  let { detail, loading = false, error, group: initialGroup = 'year', deleting = false, renames, searching = false,
    onretry, onmonitor, onunit, onrefresh, onsearch, onsearchwork, onrename, ondelete, addingWork = false, workErrors = {}, onaddwork }: Props = $props();

  // svelte-ignore state_referenced_locally
  let group = $state(initialGroup);
  // svelte-ignore state_referenced_locally
  let deleteOpen = $state(deleting);
  let renameOpen = $state(false);
  // svelte-ignore state_referenced_locally
  let workOpen = $state(addingWork);
  // svelte-ignore state_referenced_locally
  let workFieldErrors = $state<Record<string, string>>(workErrors);
  let work = $state<LocalWorkInput>({ title: '', firstYear: null, series: '', seriesPosition: '', formats: ['ebook'] });
  let savingWork = $state(false);
  async function addWork() {
    savingWork = true;
    try {
      const errs = await onaddwork?.(work);
      workFieldErrors = errs ?? {};
      if (!errs) workOpen = false;
    } finally {
      savingWork = false;
    }
  }
  $effect(() => { if (renames) renameOpen = true; });

  const a = $derived(detail?.author);
  const groups = $derived(detail ? (group === 'series' ? seriesGroups(detail.works, detail.series) : [{ name: '', works: detail.works.slice().sort(workOrder) }]) : []);
  const have = (f: BookFormat) => detail?.works.filter((w) => w.units[f]?.status === 'have' || w.units[f]?.status === 'cutoff_unmet').length ?? 0;
  const wanted = (f: BookFormat) => detail?.works.filter((w) => w.units[f]?.wanted).length ?? 0;
  const refreshing = $derived(!!detail && !detail.works.length && new Date(detail.author.refreshedAt).getTime() <= 0);

  const entity = $derived({
    title: a?.name ?? 'Author', kind: 'book' as const, art: null,
    meta: a ? [a.path, a.tags.join(', ')].filter(Boolean).join(' · ') : '',
    back: { href: '#/library/books', label: 'Books' },
    monitor: (a?.monitored ? 'monitored' : 'unmonitored') as MonitorState,
    facts: detail ? [
      ...formats.filter((f) => wanted(f)).map((f) => ({ label: `${formatLabel[f]}s on disk`, value: `${have(f)} of ${wanted(f)} wanted` })),
      { label: 'Works', value: String(detail.works.length) },
    ] : [],
    menu: [
      { id: 'refresh', label: 'Refresh metadata', icon: 'refresh' as const },
      { id: 'rename', label: 'Preview renames', icon: 'file' as const },
      { id: 'local', label: 'Add a local work', icon: 'plus' as const },
      { id: 'delete', label: 'Delete…', icon: 'trash' as const, danger: true },
    ],
  });

  function onmenu(id: string) {
    if (id === 'refresh') onrefresh?.();
    else if (id === 'rename') onrename?.();
    else if (id === 'local') workOpen = true;
    else if (id === 'delete') deleteOpen = true;
  }

  const columns: Column<BookWorkRow>[] = [
    { id: 'title', label: 'Work', value: (w) => w.title, phone: 'title' },
    { id: 'year', label: 'Year', width: '4rem', phone: 'meta', value: (w) => w.firstYear || '—' },
    { id: 'series', label: 'Series', width: '10rem', phone: 'hidden', value: (w) => (w.series ? `${w.series}${w.seriesPosition ? ` #${w.seriesPosition}` : ''}` : '') },
    { id: 'ebook', label: 'Ebook', width: '13rem', phone: 'trailing' },
    { id: 'audiobook', label: 'Audiobook', width: '13rem', phone: 'hidden' },
  ];
</script>

{#snippet unitCell(w: BookWorkRow, f: BookFormat)}
  {@const u = w.units[f]}
  {#if u}
    <span class="unit">
      <MonitorToggle item="{w.title} {f}" state={u.wanted ? 'monitored' : 'unmonitored'} size="sm" onchange={(s) => onunit?.(u, s === 'monitored')} />
      <StatusBadge family="item" value={unitItemStatus(u)} size="sm" detail={unitSummary(u).split(' · ')[1]} />
    </span>
  {:else}<span class="none">—</span>{/if}
{/snippet}

{#snippet cell(w: BookWorkRow, c: Column<BookWorkRow>)}
  {#if c.id === 'title'}<a class="title" href="#/library/books/works/{w.id}">{w.title}</a>{#if w.local}<span class="none"> · local</span>{/if}
  {:else if c.id === 'ebook' || c.id === 'audiobook'}{@render unitCell(w, c.id)}
  {:else}{c.value?.(w)}{/if}
{/snippet}

{#snippet headActions()}
  <Button icon="search" loading={searching} disabled={searching} onclick={() => onsearch?.()}>Search wanted</Button>
{/snippet}

{#snippet body()}
  {#if refreshing}
    <EmptyState title="Fetching works" icon="refresh" level={2}>lootarr is reading {a?.name}'s works from Open Library; they appear here in a moment.</EmptyState>
  {:else if detail && !detail.works.length}
    <EmptyState title="No works yet" icon="book" level={2}>Open Library lists no works for {a?.name} inside the metadata profile. Refresh later, or add a local work.</EmptyState>
  {:else}
    <div class="works">
      <SegmentedControl label="Group works" value={group} onchange={(v) => (group = v as 'year' | 'series')} size="sm"
        options={[{ value: 'year', label: 'By year' }, { value: 'series', label: 'By series' }]} />
      {#each groups as g (g.name)}
        <section aria-label={g.name || 'Works'}>
          {#if g.name}<h3>{g.name}</h3>{/if}
          <DataTable label="{g.name || a?.name || ''} works" rows={g.works} {columns} rowKey={(w) => String(w.id)} {cell} noun="work"
            loading={loading && !detail} rowActions={() => [{ id: 'open', label: 'Open', icon: 'arrow-right' }, { id: 'search', label: 'Search wanted formats', icon: 'search' }]}
            onaction={(id, w) => (id === 'search' ? onsearchwork?.(w) : (location.hash = `#/library/books/works/${w.id}`))}
            height="min(36rem, calc({Math.max(g.works.length, 2)} * 2.75rem + 3rem))" />
        </section>
      {/each}
    </div>
  {/if}
{/snippet}

{#snippet drawer()}
  <Drawer bind:open={workOpen} title="Add a local work" subtitle="For a work of {a?.name ?? 'the author'} Open Library does not list" size="sm">
    <div class="form">
      <TextField label="Title" bind:value={work.title} error={workFieldErrors.title} required />
      <NumberField label="First published" bind:value={work.firstYear} error={workFieldErrors.firstYear} min={0} />
      <TextField label="Series" bind:value={work.series} error={workFieldErrors.series} />
      <TextField label="Position in the series" bind:value={work.seriesPosition} error={workFieldErrors.seriesPosition} placeholder="2" />
      <MultiselectField label="Formats" bind:value={work.formats} error={workFieldErrors.formats} columns={2}
        options={formats.map((f) => ({ value: f, label: formatLabel[f] }))} />
    </div>
    {#snippet footer()}
      <Button onclick={() => (workOpen = false)}>Cancel</Button>
      <Button variant="primary" loading={savingWork} disabled={savingWork} onclick={addWork}>Add work</Button>
    {/snippet}
  </Drawer>
  <Drawer bind:open={renameOpen} title="Rename preview" subtitle="Where {a?.name ?? 'the author'}'s files move under the current naming; nothing changes yet" size="lg">
    {#if renames?.length}
      <ul class="renames">
        {#each renames as r (r.fileId)}<li><span class="from">{r.from}</span><span class="to">→ {r.to}</span></li>{/each}
      </ul>
    {:else}
      <EmptyState size="sm" title="Every file already has its name" icon="check" level={3}>The files match the book naming; nothing would move.</EmptyState>
    {/if}
  </Drawer>
{/snippet}

<DetailPage entity={{ ...entity, actions: detail ? headActions : undefined, onmonitor: (s) => onmonitor?.(s === 'monitored'), onmenu }} children={body} {drawer}
  loading={loading && !detail} error={error?.message} errorCode={error?.label} {onretry} />

{#if a}
  <ConfirmDialog bind:open={deleteOpen} title="Delete {a.name}?" confirmLabel="Delete author" undoable={false}
    consequences={[`Removes ${count(detail?.works.length ?? 0, 'work')} from the library and stops searching for them`, 'History about them is kept']}
    choices={[
      { value: 'keep', label: 'Keep their files', description: 'The folder stays on disk; you can add the author again later.' },
      { value: 'files', label: 'Delete their files too', description: 'The ebook and audiobook files are deleted from disk.', consequences: ['Deletes the files under ' + a.path] },
    ]}
    onconfirm={(c) => { deleteOpen = false; ondelete?.(c === 'files'); }} oncancel={() => (deleteOpen = false)} />
{/if}

<style>
  .form { display: grid; gap: var(--space-4); }
  .works { display: grid; gap: var(--space-4); }
  h3 { margin: 0 0 var(--space-2); font-size: var(--text-md); font-weight: var(--weight-semibold); }
  .title { color: var(--ink); text-decoration: none; font-weight: var(--weight-medium); }
  .title:hover { text-decoration: underline; }
  .unit { display: inline-flex; align-items: center; gap: var(--space-2); }
  .none { color: var(--ink-muted); font-size: var(--text-sm); }
  .renames { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--space-3); }
  .renames li { display: grid; gap: var(--space-0-5); font-family: var(--font-mono); font-size: var(--text-xs); overflow-wrap: anywhere; }
  .from { color: var(--ink-muted); }
</style>
