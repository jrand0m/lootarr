<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Search › Releases (view): the query bar (words, kind, indexers, categories), each indexer's
  progress, the merged results and the grab dialog. Every state has its own words: nothing searched
  yet, searching, some indexers failed, every indexer failed, nothing found and no indexers set up.
  The routed screen streams the search and answers the dialog's questions.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import SourceProgressStrip, { type SourceProgress } from '../../../lib/components/molecules/SourceProgressStrip/SourceProgressStrip.svelte';
  import type { PickerOption } from '../../../lib/components/molecules/AsyncPicker/AsyncPicker.svelte';
  import FilterBar from '../../../lib/components/organisms/FilterBar/FilterBar.svelte';
  import GrabItemDialog, { type DialogAnswer } from '../../../lib/components/organisms/GrabItemDialog/GrabItemDialog.svelte';
  import type { DecisionReason } from '../../../lib/components/organisms/DecisionPanel/DecisionPanel.svelte';
  import ReleaseSearchTable, { categoryName, type GrabFocus, type SearchRow } from '../../../lib/components/organisms/ReleaseSearchTable/ReleaseSearchTable.svelte';
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import type { FilterFacet, FilterState } from '../../../lib/filters/url';
  import { formatCount } from '../../../lib/format/quantity';
  import { canSearch, type SearchQuery, type SearchStatus } from '../../search.svelte';

  interface Props {
    query: SearchQuery;
    status: SearchStatus;
    rows: SearchRow[];
    sources: SourceProgress[];
    /** Indexers that ended without an answer. */
    failures?: SourceProgress[];
    streaming?: boolean;
    /** The search was refused before it started. */
    error?: string;
    /** The search kept only the first results. */
    truncated?: boolean;
    kinds: { value: string; label: string }[];
    indexers: { value: string; label: string }[];
    onsearch: (q: SearchQuery) => void;
    /** Library items for a release: the ones its title names first. */
    suggest: (row: SearchRow, text: string) => Promise<PickerOption[]>;
    /** The decision for a release and an item; `shadow` when that kind only records grabs. */
    decide: (row: SearchRow, item: PickerOption) => Promise<{ answer: DialogAnswer; shadow: boolean }>;
    ongrab: (row: SearchRow, item: PickerOption, overridden: DecisionReason[]) => Promise<boolean>;
    parseHref?: (row: SearchRow) => string;
    /** Opens the grab dialog for this row on mount (stories). */
    grabbing?: { row: SearchRow; initial?: PickerOption };
    now?: number;
  }
  let {
    query, status, rows, sources, failures = [], streaming = false, error, truncated = false, kinds, indexers, onsearch, suggest, decide, ongrab,
    parseHref, grabbing, now,
  }: Props = $props();

  const categories = [
    { value: '2000', label: 'Movies' }, { value: '5000', label: 'TV' }, { value: '3000', label: 'Audio' }, { value: '7000', label: 'Books' },
  ];
  const facets = $derived<FilterFacet[]>([
    { id: 'kind', label: 'Kind', options: kinds, multiple: false },
    ...(indexers.length ? [{ id: 'indexers', label: 'Indexers', options: indexers }] : []),
    { id: 'cats', label: 'Categories', options: categories },
  ]);
  const toFilter = (q: SearchQuery): FilterState => ({
    q: q.q, facets: Object.fromEntries(Object.entries({ kind: q.kind ? [q.kind] : [], indexers: q.indexers, cats: q.cats }).filter(([, v]) => v.length)),
  });
  // svelte-ignore state_referenced_locally
  let filter = $state(toFilter(query));
  const current = $derived<SearchQuery>({
    q: filter.q, kind: filter.facets.kind?.[0] ?? '', indexers: filter.facets.indexers ?? [], cats: filter.facets.cats ?? [],
  });
  const ready = $derived(canSearch(current));

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (ready) onsearch(current);
  }

  // The grab dialog: one release at a time, its item chosen from the library.
  let open = $state(false);
  let row = $state<SearchRow>();
  let initial = $state<PickerOption>();
  let focus = $state<GrabFocus>('grab');
  let shadow = $state(false);
  let sending = $state(false);
  let session = $state(0);

  async function grab(r: SearchRow, f: GrabFocus, first?: PickerOption) {
    row = r;
    focus = f;
    shadow = false;
    // With no typed text the library answers only the items the release title names.
    initial = first ?? (await suggest(r, '').catch(() => []))[0];
    session++;
    open = true;
  }
  $effect(() => {
    const g = grabbing;
    if (g) untrack(() => void grab(g.row, 'grab', g.initial));
  });

  const book = (r: SearchRow) => query.kind === 'book' || categoryName(r.release.categories) === 'Books';
  const unsupported = $derived(row && book(row) ? 'Books can’t be grabbed from Search yet.' : undefined);
  const addPaths: Record<string, string> = { TV: '#/library/tv/add', Audio: '#/library/music/add' };
  const addHref = $derived(row ? addPaths[categoryName(row.release.categories)] ?? '#/library/movies/add' : undefined);

  async function dialogDecide(item: PickerOption): Promise<DialogAnswer> {
    const r = await decide(row!, item);
    shadow = r.shadow;
    return r.answer;
  }
  async function dialogGrab(item: PickerOption, overridden: DecisionReason[]) {
    sending = true;
    try {
      if (await ongrab(row!, item, overridden)) open = false;
    } finally {
      sending = false;
    }
  }
  const research = () => { open = false; onsearch(query); };
  const shown = $derived(rows.length);
  const summary = $derived(shown ? `${formatCount(shown)} ${shown === 1 ? 'release' : 'releases'}${streaming ? ' so far' : ''}` : undefined);
</script>

<ListPage title="Search" description="Search every indexer at once and grab a release for a library item">
  {#snippet body()}
  <form class="query" role="search" aria-label="Search indexers" onsubmit={submit}>
    <FilterBar {facets} bind:value={filter} searchLabel="Search for" placeholder="Title, year, quality…" {summary}>
      {#snippet trailing()}
        <Button type="submit" variant="primary" icon="search" disabled={!ready} loading={streaming}>Search</Button>
      {/snippet}
    </FilterBar>
  </form>

  {#if sources.length}
    <SourceProgressStrip {sources} label="Indexers" unit="releases" compact={!streaming && status === 'results'} />
  {/if}

  {#if status === 'partial'}
    <Banner tone="warn" icon="alert-triangle" title="Some indexers did not answer">
      {failures.map((f) => `${f.name}: ${f.reason ?? f.state}`).join(' · ')}. The results of the others are below.
    </Banner>
  {/if}
  {#if truncated}
    <Banner tone="info" icon="info">Showing the first {formatCount(shown)} releases. Narrow the search to see the rest.</Banner>
  {/if}

  {#if status === 'idle'}
    <EmptyState title="Search every indexer at once" icon="search" level={2}>
      Type what you are looking for and press Enter. Narrow it by kind, indexer or category; press / to jump to the search box.
    </EmptyState>
  {:else if status === 'noIndexers'}
    <EmptyState title="No indexers to search yet" icon="search" level={2}>
      Add an indexer and every search here asks it.
      {#snippet actions()}<Button href="#/settings/indexers" variant="primary" icon="plus">Add an indexer</Button>{/snippet}
    </EmptyState>
  {:else if status === 'error'}
    <ErrorState title={error ? 'Couldn’t start this search' : 'No indexer answered'} level={2} onretry={() => onsearch(query)}>
      {#if error}{error}{:else}
        <ul class="failures">{#each failures as f (f.id)}<li><strong>{f.name}</strong>: {f.reason ?? f.state}</li>{/each}</ul>
      {/if}
    </ErrorState>
  {:else if status === 'empty'}
    <EmptyState title="Nothing found" icon="search" level={2}>No indexer returned a release for “{query.q}”. Try fewer words or another kind.</EmptyState>
  {:else}
    <ReleaseSearchTable {rows} loading={status === 'loading'} ongrab={(r, f) => void grab(r, f)} {parseHref} now={now === undefined ? undefined : new Date(now)} />
  {/if}
  {/snippet}
</ListPage>

{#if row}
  {#key session}
    <GrabItemDialog bind:open release={row.release} search={(text) => suggest(row!, text)} {initial} decide={dialogDecide} ongrab={dialogGrab}
      {focus} {shadow} {unsupported} {addHref} grabbing={sending} onresearch={research} {now} />
  {/key}
{/if}

<style>
  .query { display: contents; }
  .failures { margin: 0; padding-inline-start: var(--space-5); text-align: start; }
</style>
