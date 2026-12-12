<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Library › Books › author (routed): loads the author, turns the view's actions into API calls. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { toApiError } from '../../api/client';
  import type { BookAuthorDetail, BookRename, BookUnitView, BookWorkRow, SearchSummary } from '../../api/types';
  import { indexerTrouble, noGrabAction } from '../../model';
  import AuthorDetailView, { type LocalWorkInput } from './AuthorDetailView.svelte';
  import type { ScreenProps } from '../../screen';

  let { params = {} }: ScreenProps = $props();
  const { api, live, toasts, navigate } = app();
  // svelte-ignore state_referenced_locally
  const id = Number(params.id);

  const detail = new Resource((s) => api.get<BookAuthorDetail>(`books/authors/${id}`, undefined, s));
  onMount(() => {
    void detail.load();
    return refetchOn(live, ['item.*', 'import.completed', 'file.deleted'], () => void detail.load(true), 600);
  });

  async function act(what: string, fn: () => Promise<unknown>) {
    try {
      await fn();
      void detail.load(true);
    } catch (e) {
      toasts.push({ message: what, detail: toApiError(e).message, tone: 'error' });
    }
  }

  let searching = $state(false);
  async function search(path: string) {
    if (searching) return;
    searching = true;
    try {
      const s = await api.post<SearchSummary>(path);
      toasts.push(s.grabbed || s.shadowed
        ? { message: s.grabbed ? `Grabbed ${s.grabbed}` : `Would grab ${s.shadowed} (shadow mode)`, tone: 'ok', actionLabel: 'Open queue', onaction: () => navigate('/activity/queue') }
        : { message: s.releases ? 'No release was good enough to grab' : 'No releases found', detail: indexerTrouble(s) ? `${indexerTrouble(s)}.` : `${s.releases} releases checked across ${s.indexers} indexers.`,
          tone: indexerTrouble(s) ? 'warn' : 'info', ...noGrabAction(s, { indexers: () => navigate('/settings/indexers') }) });
    } catch (e) {
      toasts.push({ message: 'The search did not run', detail: toApiError(e).message, tone: 'error' });
    } finally {
      searching = false;
    }
  }

  async function searchWork(w: BookWorkRow) {
    for (const u of Object.values(w.units)) if (u?.wanted) await search(`books/units/${u.unitId}/search`);
  }

  let renames = $state<BookRename[] | undefined>();
  async function preview() {
    try {
      renames = await api.get<BookRename[]>(`books/authors/${id}/rename`);
    } catch (e) {
      toasts.push({ message: 'The rename preview failed', detail: toApiError(e).message, tone: 'error' });
    }
  }

  async function remove(deleteFiles: boolean) {
    try {
      await api.del(`books/authors/${id}`, { deleteFiles });
      toasts.push({ message: `Deleted ${detail.data?.author.name}`, tone: 'ok' });
      navigate('/library/books');
    } catch (e) {
      toasts.push({ message: 'The author was not deleted', detail: toApiError(e).message, tone: 'error' });
    }
  }

  async function addWork(w: LocalWorkInput): Promise<Record<string, string> | void> {
    try {
      await api.post(`books/authors/${id}/works`, { ...w, firstYear: w.firstYear ?? 0 });
      toasts.push({ message: `Added ${w.title}`, tone: 'ok' });
      void detail.load(true);
    } catch (e) {
      const x = toApiError(e);
      if (x.field) return { [x.field]: x.message };
      return { title: x.message };
    }
  }
</script>

<AuthorDetailView detail={detail.data} loading={detail.loading} error={detail.error} {renames} {searching} onretry={() => void detail.load()}
  onmonitor={(on) => act('Monitoring was not changed', () => api.put(`books/authors/${id}`, { monitored: on }))}
  onunit={(u: BookUnitView, on) => act('Wanting was not changed', () => api.put('books/units/monitor', { ids: [u.unitId], monitored: on }))}
  onrefresh={() => act('The refresh failed', () => api.post(`books/authors/${id}/refresh`))}
  onsearch={() => void search(`books/authors/${id}/search`)} onsearchwork={(w) => void searchWork(w)} onrename={preview} ondelete={remove} onaddwork={addWork} />
