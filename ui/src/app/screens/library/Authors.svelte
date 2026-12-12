<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Library › Books (routed): loads authors and profiles, turns the view's actions into API calls; the add dialog at …/add. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import { currentRoute } from '../../../lib/route/hash';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { toApiError } from '../../api/client';
  import type { BookAuthor, BookAuthorRow, BookLookup, BookProfiles, BookWorkDetail, RootFolder, SearchSummary } from '../../api/types';
  import { count } from '../../tv';
  import AuthorsView, { type MassEdit } from './AuthorsView.svelte';
  import AddBook, { type AddRequest } from './AddBook.svelte';
  import type { ScreenProps } from '../../screen';

  let { screen }: ScreenProps = $props();
  const { api, live, toasts, navigate } = app();

  let rowsAll = $state<BookAuthorRow[]>([]);
  const list = new Resource((signal) => api.all<BookAuthorRow>('books/authors', { signal, onpage: (r) => { if (!signal.aborted) rowsAll = r; } }));
  const profiles = new Resource((s) => api.get<BookProfiles>('books/profiles', undefined, s));
  const roots = new Resource((s) => api.list<RootFolder>('rootfolders', undefined, s));
  async function load(quiet = false) {
    await list.load(quiet);
    if (list.data) rowsAll = list.data;
  }
  onMount(() => {
    void load();
    void profiles.load();
    void roots.load();
    return refetchOn(live, ['item.*', 'import.completed', 'file.deleted'], () => void load(true), 600);
  });

  let selected = $state<string[]>([]);

  async function massEdit(ids: number[], edit: MassEdit) {
    try {
      const r = await api.put<{ updated: number }>('books/authors', { ids, ...edit });
      toasts.push({ message: `Updated ${count(r.updated ?? ids.length, 'author')}`, tone: 'ok' });
      void load(true);
    } catch (e) {
      toasts.push({ message: 'The authors were not changed', detail: toApiError(e).message, tone: 'error' });
    }
  }

  async function search(ids: number[]) {
    const results = await Promise.allSettled(ids.map((id) => api.post<SearchSummary>(`books/authors/${id}/search`)));
    const ok = results.filter((r): r is PromiseFulfilledResult<SearchSummary> => r.status === 'fulfilled');
    const grabbed = ok.filter((r) => r.value.grabbed).length;
    const failed = results.length - ok.length;
    toasts.push({
      message: grabbed ? `Grabbed books for ${count(grabbed, 'author')}` : 'Search finished; nothing accepted to grab',
      detail: failed ? `${count(failed, 'search', 'searches')} failed; check System › Health.` : undefined,
      tone: failed ? 'warn' : grabbed ? 'ok' : 'info',
      ...(grabbed ? { actionLabel: 'Open queue', onaction: () => navigate('/activity/queue') } : {}),
    });
  }

  let deleting = $state<BookAuthorRow | undefined>();
  let deleteOpen = $state(false);
  async function remove(a: BookAuthorRow, choice: string | undefined) {
    deleteOpen = false;
    try {
      await api.del(`books/authors/${a.id}`, { deleteFiles: choice === 'files' });
      rowsAll = rowsAll.filter((r) => r.id !== a.id);
      toasts.push({ message: `Deleted ${a.name}`, detail: choice === 'files' ? 'Their files were deleted too.' : 'Their files stay on disk.', tone: 'ok' });
    } catch (e) {
      toasts.push({ message: `Couldn't delete ${a.name}`, detail: toApiError(e).message, tone: 'error' });
    }
  }

  function onaction(action: string, a: BookAuthorRow) {
    if (action === 'search') void search([a.id]);
    else if (action === 'open') navigate(`/library/books/${a.id}`);
    else if (action === 'delete') { deleting = a; deleteOpen = true; }
  }

  async function lookup(term: string, signal: AbortSignal): Promise<BookLookup> {
    try {
      return await api.get<BookLookup>('books/lookup', { term }, signal);
    } catch (e) {
      throw toApiError(e);
    }
  }

  async function submit(req: AddRequest): Promise<string> {
    const { mode, ...body } = req;
    try {
      if (mode === 'author') {
        const a = await api.post<BookAuthor>('books/authors', body);
        toasts.push({ message: `Added ${a.name}`, detail: req.searchNow ? 'Searching for wanted books now.' : 'Wanted works show up in Wanted once they are out.', tone: 'ok' });
        void load(true);
        return `/library/books/${a.id}`;
      }
      const d = await api.post<BookWorkDetail>('books/works', body);
      toasts.push({ message: `Added ${d.work.title}`, detail: req.searchNow ? 'Searching for it now.' : `Wanted under ${d.author.name}.`, tone: 'ok' });
      void load(true);
      return `/library/books/works/${d.work.id}`;
    } catch (e) {
      throw toApiError(e);
    }
  }

  async function setMonitored(a: BookAuthorRow, on: boolean) {
    await massEdit([a.id], { monitored: on });
  }
</script>

<AuthorsView rows={rowsAll} profiles={profiles.data} loading={list.loading} error={list.error} bind:selected syncUrl
  onretry={() => void load()} {onaction} onmonitor={setMonitored} onsearch={(ids) => void search(ids)} onmassedit={massEdit} />

{#if deleting}
  <ConfirmDialog bind:open={deleteOpen} title="Delete {deleting.name}?" confirmLabel="Delete author" undoable={false}
    consequences={['Removes the author and every work from the library and stops searching for them', 'History about them is kept']}
    choices={[
      { value: 'keep', label: 'Keep their files', description: 'The folder stays on disk; you can add the author again later.' },
      { value: 'files', label: 'Delete their files too', description: 'The ebook and audiobook files are deleted from disk.', consequences: ['Deletes the files under ' + deleting.path] },
    ]}
    onconfirm={(c) => remove(deleting!, c)} oncancel={() => (deleteOpen = false)} />
{/if}

{#if screen === 'addBook'}
  <AddBook profiles={profiles.data} roots={roots.data ?? []} mode={currentRoute().params.get('mode') === 'book' ? 'book' : 'author'} {lookup} {submit}
    onclose={() => navigate('/library/books')} onopen={(href) => navigate(href)} />
{/if}
