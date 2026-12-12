<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Add author or book (Dialog). Author mode looks up by name, picks a match (birth year and best
  known work tell same-named authors apart) and adds the author with formats, profiles, monitoring
  and new-work handling. Book mode looks up a title or ISBN and adds that one work (its author
  joins the library with only this work wanted). Lookup and add come from the caller.
-->
<script lang="ts">
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Spinner from '../../../lib/components/atoms/Spinner/Spinner.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import TextInput from '../../../lib/components/atoms/TextInput/TextInput.svelte';
  import SegmentedControl from '../../../lib/components/molecules/SegmentedControl/SegmentedControl.svelte';
  import EnumField from '../../../lib/components/molecules/EnumField/EnumField.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import Field from '../../../lib/components/molecules/Field/Field.svelte';
  import ListField from '../../../lib/components/molecules/ListField/ListField.svelte';
  import MultiselectField from '../../../lib/components/molecules/MultiselectField/MultiselectField.svelte';
  import PathField from '../../../lib/components/molecules/PathField/PathField.svelte';
  import Dialog from '../../../lib/components/organisms/Dialog/Dialog.svelte';
  import type { BookFormat, BookLookup, BookProfiles, RootFolder } from '../../api/types';
  import { addErrors, bookMonitorModes, formatLabel, formats as allFormats, isbn, newWorksOptions } from '../../books';

  /** A failed lookup or add, as the API answered it. */
  export interface AddFailure { code?: string; label?: string; field?: string; message: string }
  export interface AddRequest {
    mode: 'author' | 'book'; olId: string; rootFolder: string; formats: BookFormat[]; ebookProfile: string; audiobookProfile: string;
    metadataProfile: string; monitor: string; newWorks: string; tags: string[]; searchNow: boolean;
  }

  interface Props {
    mode?: 'author' | 'book';
    profiles?: BookProfiles;
    roots?: RootFolder[];
    /** Story state: the term typed. */
    term?: string;
    lookup: (term: string, signal: AbortSignal) => Promise<BookLookup>;
    /** Adds; resolves with the new item's path, or rejects with an AddFailure. */
    submit: (req: AddRequest) => Promise<string>;
    onclose: () => void;
    onopen?: (href: string) => void;
    /** Story state: field errors shown on the form. */
    errors?: Record<string, string>;
  }
  let { mode: initialMode = 'author', profiles, roots = [], term: initialTerm = '', lookup, submit, onclose, onopen, errors = {} }: Props = $props();

  let open = $state(true);
  // svelte-ignore state_referenced_locally
  let mode = $state<'author' | 'book'>(initialMode);
  // svelte-ignore state_referenced_locally
  let term = $state(initialTerm);
  let result = $state<BookLookup>({ authors: [], works: [] });
  let searching = $state(false);
  let lookupError = $state<AddFailure | undefined>();
  let picked = $state<string | undefined>();
  let rootFolder = $state('');
  let formats = $state<string[]>(['ebook']);
  let ebookProfile = $state('');
  let audiobookProfile = $state('');
  let metadataProfile = $state('');
  let monitor = $state('all');
  let newWorks = $state('all');
  let tags = $state<string[]>([]);
  let saving = $state<'add' | 'search' | undefined>();
  // svelte-ignore state_referenced_locally
  let fieldErrors = $state<Record<string, string>>(errors);
  let saveError = $state<string | undefined>();

  $effect(() => {
    if (!rootFolder) rootFolder = roots.find((r) => r.kind === 'book' && r.accessible)?.path ?? roots.find((r) => r.kind === 'book')?.path ?? '';
  });
  $effect(() => {
    if (!profiles) return;
    ebookProfile ||= profiles.defaults.ebook ?? profiles.ebook[0]?.key ?? '';
    audiobookProfile ||= profiles.defaults.audiobook ?? profiles.audiobook[0]?.key ?? '';
    metadataProfile ||= profiles.defaults.metadata ?? profiles.metadata[0]?.key ?? '';
  });

  // Look up 350 ms after typing stops; a newer term cancels the older request.
  $effect(() => {
    const q = term.trim();
    const m = mode;
    if (q.length < 2) { result = { authors: [], works: [] }; searching = false; lookupError = undefined; return; }
    const c = new AbortController();
    searching = true;
    const t = setTimeout(async () => {
      try {
        const r = await lookup(m === 'book' && isbn(q) ? `isbn:${isbn(q)}` : q, c.signal);
        if (c.signal.aborted) return;
        result = r;
        lookupError = undefined;
        const ids = (m === 'author' ? r.authors : r.works).filter((x) => !x.libraryId).map((x) => x.id);
        if (!picked || !ids.includes(picked)) picked = ids[0];
      } catch (e) {
        if (!c.signal.aborted) { lookupError = e as AddFailure; result = { authors: [], works: [] }; }
      } finally {
        if (!c.signal.aborted) searching = false;
      }
    }, 350);
    return () => { clearTimeout(t); c.abort(); };
  });

  const hits = $derived(mode === 'author'
    ? result.authors.map((a) => ({ id: a.id, name: a.name, libraryId: a.libraryId,
      facts: [a.birthYear ? `born ${a.birthYear}` : '', a.workCount ? `${a.workCount} works` : '', a.topWork ? `known for ${a.topWork}` : ''].filter(Boolean).join(' · ') }))
    : result.works.map((w) => ({ id: w.id, name: w.title, libraryId: w.libraryId,
      facts: [w.authorName, w.firstYear ? String(w.firstYear) : '', w.series, w.edition?.isbn13?.[0] ? `ISBN ${w.edition.isbn13[0]}` : '', w.edition?.publishers?.[0] ?? ''].filter(Boolean).join(' · ') })));
  const choice = $derived(hits.find((h) => h.id === picked && !h.libraryId));
  const locations = $derived(roots.filter((r) => r.kind === 'book').map((r) => ({
    path: r.path, label: 'Books', free: r.freeSpace || undefined, access: r.accessible ? 'writable' as const : 'unreachable' as const,
    problem: r.accessible ? undefined : 'lootarr cannot reach this folder',
  })));
  const ownHref = (id: number) => (mode === 'author' ? `#/library/books/${id}` : `#/library/books/works/${id}`);

  async function add(searchNow: boolean) {
    if (!choice || saving) return;
    const req = { mode, olId: choice.id, rootFolder, formats: formats as BookFormat[], ebookProfile, audiobookProfile, metadataProfile, monitor, newWorks, tags, searchNow };
    fieldErrors = addErrors(req);
    if (Object.keys(fieldErrors).length) return;
    saving = searchNow ? 'search' : 'add';
    saveError = undefined;
    try {
      const href = await submit(req);
      open = false;
      onclose();
      onopen?.(href);
    } catch (e) {
      const x = e as AddFailure;
      if (x.field) fieldErrors = { [x.field]: x.message };
      else saveError = x.code === 'kind_mode' ? 'Books are turned off in the config, so nothing can be added. Enable the book media kind first.' : x.message;
    } finally {
      saving = undefined;
    }
  }

  function close() {
    open = false;
    onclose();
  }
</script>

<Dialog bind:open title={mode === 'author' ? 'Add author' : 'Add book'} size="lg" onclose={() => onclose()}>
  <div class="add">
    <SegmentedControl label="What to add" value={mode} onchange={(v) => { mode = v as 'author' | 'book'; picked = undefined; }}
      options={[{ value: 'author', label: 'An author', icon: 'user' }, { value: 'book', label: 'One book', icon: 'book' }]} />
    <Field label={mode === 'author' ? 'Search by author name' : 'Search by title or ISBN'}
      help={mode === 'author' ? 'A name such as Ada Quill, or an Open Library id such as ol:OL1A.' : 'A title, or an ISBN-10 or ISBN-13 with or without dashes.'}>
      {#snippet children(c)}
        <!-- svelte-ignore a11y_autofocus -->
        <TextInput type="search" icon="search" id={c.id} aria-describedby={c.describedby} bind:value={term} autofocus autocomplete="off"
          placeholder={mode === 'author' ? 'Author name' : 'Title or ISBN'} />
      {/snippet}
    </Field>

    {#if searching && !hits.length}
      <p class="searching" role="status"><Spinner size="sm" /><span>Looking up “{term.trim()}”…</span></p>
    {:else if lookupError?.code === 'no_metadata'}
      <EmptyState size="sm" title="No book metadata source yet" icon="book" level={3}>
        Add Open Library in Settings › Plugins, then search again; it answers authors, works, editions and covers.
        {#snippet actions()}<Button href="#/settings/plugins">Open plugins</Button>{/snippet}
      </EmptyState>
    {:else if lookupError}
      <ErrorState size="sm" title="The lookup failed" code={lookupError.label} healthHref="#/system/health" level={3}
        onretry={() => { const t = term; term = ''; queueMicrotask(() => (term = t)); }}>
        {lookupError.code === 'kind_mode' ? 'Books are turned off in the config. Nothing was added.' : `${lookupError.message} Nothing was added.`}
      </ErrorState>
    {:else if term.trim().length >= 2 && !hits.length && !searching}
      <EmptyState size="sm" title="No matches for “{term.trim()}”" icon="search" level={3}>Check the spelling, or search by ISBN in book mode.</EmptyState>
    {:else if hits.length}
      <fieldset class="matches" aria-busy={searching}>
        <legend>Matches for “{term.trim()}”, best first</legend>
        {#each hits.slice(0, 8) as m, i (m.id)}
          {@const own = m.libraryId > 0}
          <label class={['opt', { chosen: picked === m.id, dim: own }]}>
            <input type="radio" name="match" value={m.id} bind:group={picked} disabled={own} />
            <span class="rank num" aria-hidden="true">{i + 1}</span>
            <span class="text">
              <span class="top"><span class="name">{m.name}</span>{#if own}<StatusBadge family="item" value="cutoff-met" size="sm" detail="in library" />{/if}</span>
              <span class="facts">{m.facts || 'No details on Open Library'}</span>
              {#if own}<span class="facts">Already in the library: <a href={ownHref(m.libraryId)} onclick={close}>open it</a></span>{/if}
            </span>
          </label>
        {/each}
      </fieldset>
    {/if}

    {#if choice}
      <div class="options">
        <PathField label="Root folder" {locations} bind:value={rootFolder} placeholder="/data/books" error={fieldErrors.rootFolder} required
          help={locations.length ? undefined : 'No book root folder is configured; add one with kind book to rootFolders in the config.'} />
        <MultiselectField label="Formats" bind:value={formats} error={fieldErrors.formats} columns={2}
          options={allFormats.map((f) => ({ value: f, label: formatLabel[f], description: f === 'ebook' ? 'EPUB, AZW3, MOBI or PDF' : 'M4B, MP3 or FLAC' }))} />
        {#if formats.includes('ebook')}
          <EnumField label="Ebook profile" bind:value={ebookProfile} error={fieldErrors.ebookProfile} options={(profiles?.ebook ?? []).map((p) => ({ value: p.key, label: p.name }))} />
        {/if}
        {#if formats.includes('audiobook')}
          <EnumField label="Audiobook profile" bind:value={audiobookProfile} error={fieldErrors.audiobookProfile} options={(profiles?.audiobook ?? []).map((p) => ({ value: p.key, label: p.name }))} />
        {/if}
        <EnumField label="Metadata profile" bind:value={metadataProfile} error={fieldErrors.metadataProfile}
          help="Decides which works are wanted on their own; every work stays visible and can be wanted by hand."
          options={(profiles?.metadata ?? []).map((p) => ({ value: p.key, label: p.name }))} />
        {#if mode === 'author'}
          <EnumField label="Monitor" bind:value={monitor} error={fieldErrors.monitor} options={bookMonitorModes} help={bookMonitorModes.find((o) => o.value === monitor)?.description} />
          <EnumField label="New works" bind:value={newWorks} error={fieldErrors.newWorks} options={newWorksOptions} help={newWorksOptions.find((o) => o.value === newWorks)?.description} />
        {/if}
        <div class="tags"><ListField label="Tags" itemLabel="tag" bind:value={tags} error={fieldErrors.tags} placeholder="favourites" /></div>
      </div>
      {#if saveError}<p class="err" role="alert">{saveError}</p>{/if}
    {/if}
  </div>
  {#snippet actions()}
    <Button onclick={close}>Cancel</Button>
    <Button disabled={!choice || !!saving} loading={saving === 'add'} onclick={() => add(false)}>Add</Button>
    <Button variant="primary" icon="search" disabled={!choice || !!saving} loading={saving === 'search'} onclick={() => add(true)}>Add and search</Button>
  {/snippet}
</Dialog>

<style>
  .add { display: grid; gap: var(--space-5); }
  .searching { display: flex; align-items: center; gap: var(--space-2); color: var(--ink-muted); }
  fieldset { border: 0; margin: 0; padding: 0; display: grid; gap: var(--space-2); min-width: 0; }
  legend { font-size: var(--text-sm); font-weight: var(--weight-medium); color: var(--ink-muted); margin-bottom: var(--space-2); }
  .opt {
    display: grid; grid-template-columns: auto auto minmax(0, 1fr); gap: var(--space-2) var(--space-3); align-items: start;
    padding: var(--space-2) var(--space-3); border: var(--border-w) solid var(--line); border-radius: var(--radius-md); cursor: pointer;
  }
  .opt:hover { background: var(--surface-hover); }
  .opt.chosen { background: var(--surface-selected); border-color: var(--accent); }
  .opt.dim { cursor: default; }
  .opt:has(input:focus-visible) { outline: var(--focus-w) solid var(--focus-ring); outline-offset: var(--focus-offset); }
  input { margin: 0.1875rem 0 0; accent-color: var(--accent); }
  input:focus-visible { outline: none; }
  .rank { font-size: var(--text-sm); color: var(--ink-subtle); line-height: 1.5; }
  .text { display: grid; gap: var(--space-0-5); min-width: 0; }
  .top { display: flex; align-items: center; gap: var(--space-2); flex-wrap: wrap; }
  .name { font-weight: var(--weight-semibold); }
  .facts { font-size: var(--text-sm); color: var(--ink-muted); }
  .facts a { color: var(--accent-ink); }
  .options { display: grid; gap: var(--space-4); grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: start; }
  .options > :global(:first-child), .tags { grid-column: 1 / -1; }
  @media (max-width: 40rem) { .options { grid-template-columns: minmax(0, 1fr); } }
  .err { color: var(--tone-error-ink); font-size: var(--text-md); }
  @media (width < 48rem), (pointer: coarse) { .opt { min-height: var(--target-min); } }
</style>
