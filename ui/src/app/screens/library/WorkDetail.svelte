<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Library › Books › work (routed): loads the work, searches a format, streams interactive search into a drawer and grabs. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import SourceProgressStrip from '../../../lib/components/molecules/SourceProgressStrip/SourceProgressStrip.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import Drawer from '../../../lib/components/organisms/Drawer/Drawer.svelte';
  import ReleaseResults from '../../../lib/components/organisms/ReleaseResults/ReleaseResults.svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { toApiError } from '../../api/client';
  import type { BookAuthorDetail, BookUnitView, BookWorkDetail, Decided, SearchSummary } from '../../api/types';
  import { grabFailure, InteractiveSearch, nothingAcceptedNote, sortOptions, type SortKey } from '../../interactive.svelte';
  import { indexerTrouble, noGrabAction } from '../../model';
  import { formatLabel } from '../../books';
  import WorkDetailView, { type EditionInput } from './WorkDetailView.svelte';
  import type { ScreenProps } from '../../screen';

  let { params = {} }: ScreenProps = $props();
  const { api, live, toasts, navigate } = app();
  // svelte-ignore state_referenced_locally
  const id = Number(params.id);

  const page = new Resource((s) => api.get<BookWorkDetail>(`books/works/${id}`, undefined, s));
  onMount(() => {
    void page.load();
    return refetchOn(live, ['item.*', 'import.completed', 'file.deleted'], () => void page.load(true), 600);
  });

  async function setUnit(u: BookUnitView, on: boolean) {
    try {
      await api.put('books/units/monitor', { ids: [u.unitId], monitored: on });
      void page.load(true);
    } catch (e) {
      toasts.push({ message: 'Wanting was not changed', detail: toApiError(e).message, tone: 'error' });
    }
  }

  let searching = $state(false);
  async function searchNow(u: BookUnitView) {
    if (searching) return;
    searching = true;
    try {
      const s = await api.post<SearchSummary>(`books/units/${u.unitId}/search`);
      toasts.push(s.grabbed || s.shadowed
        ? { message: s.grabbed ? `Grabbed ${s.grabbed}` : `Would grab ${s.shadowed} (shadow mode)`, tone: 'ok', actionLabel: 'Open queue', onaction: () => navigate('/activity/queue') }
        : { message: s.releases ? 'No release was good enough to grab' : 'No releases found', detail: indexerTrouble(s) ? `${indexerTrouble(s)}.` : `${s.releases} releases checked across ${s.indexers} indexers.`,
          tone: indexerTrouble(s) ? 'warn' : 'info', ...noGrabAction(s, { interactive: () => openInteractive(u), indexers: () => navigate('/settings/indexers') }) });
    } catch (e) {
      toasts.push({ message: 'The search did not run', detail: toApiError(e).message, tone: 'error' });
    } finally {
      searching = false;
    }
  }

  const search = new InteractiveSearch(api);
  let drawerOpen = $state(false);
  let current = $state<BookUnitView | undefined>();
  function openInteractive(u: BookUnitView, fresh = false) {
    current = u;
    drawerOpen = true;
    void search.start(`books/units/${u.unitId}/releases${fresh ? '?fresh=1' : ''}`);
  }

  let confirmGrab = $state<{ d: Decided; reasons: string[] } | undefined>();
  let confirmOpen = $state(false);
  let grabbing = $state(false);
  function grabKey(key: string, over: unknown[]) {
    const d = search.decided.find((x) => x.release.id === key);
    if (d) void grab(d, over.length > 0);
  }
  async function grab(d: Decided, confirm: boolean) {
    if (!current) return;
    grabbing = true;
    try {
      await api.post(`books/units/${current.unitId}/grabs`, { releaseId: d.release.id, confirm });
      confirmOpen = false;
      drawerOpen = false;
      search.stop();
      toasts.push({ message: `Grab sent: ${d.release.title}`, detail: 'Watch it in the queue.', tone: 'ok', actionLabel: 'Open queue', onaction: () => navigate('/activity/queue') });
    } catch (e) {
      const f = grabFailure(e);
      if (f.confirm) { confirmGrab = { d, reasons: f.reasons }; confirmOpen = true; return; }
      confirmOpen = false;
      toasts.push({ message: f.refused ? 'lootarr will not grab this release' : 'The grab was not sent', detail: (f.refused && f.reasons[0]) || f.message, tone: 'error' });
    } finally {
      grabbing = false;
    }
  }

  async function addEdition(e: EditionInput): Promise<Record<string, string> | void> {
    try {
      await api.post(`books/works/${id}/editions`, { ...e, pages: e.pages ?? 0, durationSec: e.durationSec ?? 0 });
      toasts.push({ message: 'Edition added', tone: 'ok' });
      void page.load(true);
    } catch (err) {
      const x = toApiError(err);
      if (x.field) return { [x.field]: x.message };
      toasts.push({ message: 'The edition was not added', detail: x.message, tone: 'error' });
      return { format: x.message };
    }
  }

  let mergeTargets = $state<{ value: string; label: string }[]>([]);
  async function loadTargets() {
    const a = page.data?.author.id;
    if (!a) return;
    try {
      const d = await api.get<BookAuthorDetail>(`books/authors/${a}`);
      mergeTargets = d.works.filter((x) => x.id !== id).map((x) => ({ value: String(x.id), label: x.firstYear ? `${x.title} (${x.firstYear})` : x.title }));
    } catch (e) {
      toasts.push({ message: 'The other works did not load', detail: toApiError(e).message, tone: 'error' });
    }
  }
  async function merge(into: number): Promise<string | void> {
    try {
      await api.post(`books/works/${id}/merge`, { into });
      toasts.push({ message: 'Works merged', tone: 'ok' });
      navigate(`/library/books/works/${into}`);
    } catch (e) {
      return toApiError(e).message;
    }
  }
</script>

{#snippet drawer()}
  <Drawer bind:open={drawerOpen} title="Interactive search" subtitle="{page.data?.work.title ?? ''} – {current ? formatLabel[current.format] : ''}" size="lg" onclose={() => search.stop()}>
    <div class="search">
      {#if search.sources.length && current}<SourceProgressStrip sources={search.sources} label="Indexers and sources" onrefresh={() => openInteractive(current!, true)} />{/if}
      {#if search.error}
        <ErrorState size="sm" title="The search stopped" code={search.error.label} onretry={() => current && openInteractive(current)} healthHref="#/system/health" level={3}>{search.error.message}</ErrorState>
      {/if}
      {#if search.summary && !search.ranked.length}
        <EmptyState size="sm" title={search.summary.indexers ? 'No releases found' : 'No indexers are configured'} icon="search" level={3}>
          {search.summary.indexers ? 'None of the indexers had a release of this book in this format.' : 'Add an indexer with book categories to the config, then search again.'}
        </EmptyState>
      {/if}
      {#if search.ranked.length}
        <ReleaseResults items={search.sorted.map((d) => ({ key: d.release.id, decision: search.panel(d) }))}
          sort={search.sort} {sortOptions} onsort={(v) => search.setSort(v as SortKey)} ongrab={grabKey}
          note={search.summary && !search.accepted ? nothingAcceptedNote(search.ranked.length, search.summary.rejections) : undefined} />
      {/if}
      {#if search.streaming}
        <div aria-busy="true" aria-label="Waiting for indexers"><Skeleton shape="block" height="6.5rem" /></div>
      {/if}
    </div>
  </Drawer>
{/snippet}

<WorkDetailView detail={page.data} loading={page.loading} error={page.error} {searching} onretry={() => void page.load()}
  onunit={setUnit} onsearch={(u) => void searchNow(u)} oninteractive={(u) => openInteractive(u)} onaddedition={addEdition} {mergeTargets} onmergeopen={() => void loadTargets()} onmerge={merge} {drawer} />

{#if confirmGrab}
  <ConfirmDialog bind:open={confirmOpen} variant="primary" title="Grab {confirmGrab.d.release.title} anyway?" confirmLabel="Grab anyway" loading={grabbing}
    consequences={confirmGrab.reasons.length ? confirmGrab.reasons : ['The release failed a rule that needs your confirmation.']} undoable="You can remove the download from the queue afterwards."
    onconfirm={() => grab(confirmGrab!.d, true)} oncancel={() => (confirmOpen = false)} />
{/if}

<style>
  .search { display: grid; gap: var(--space-4); }
</style>
