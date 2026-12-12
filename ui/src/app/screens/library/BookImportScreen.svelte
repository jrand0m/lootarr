<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Library › Books › import (routed): the blocked import of one download over the author's books; the import runs on confirm. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { toApiError } from '../../api/client';
  import type { BookAuthorDetail, BookPendingImport, BookWorkDetail, BookImportOutcome } from '../../api/types';
  import { formatLabel } from '../../books';
  import BookImport, { type ImportChoice, type UnitChoice } from './BookImport.svelte';
  import type { ScreenProps } from '../../screen';

  let { params = {} }: ScreenProps = $props();
  const { api, toasts, navigate } = app();
  // svelte-ignore state_referenced_locally
  const id = Number(params.id);

  const page = new Resource(async (s) => {
    const pending = await api.get<BookPendingImport>(`books/imports/${id}`, undefined, s);
    const author = await api.get<BookAuthorDetail>(`books/authors/${pending.author.id}`, undefined, s);
    const work = await api.get<BookWorkDetail>(`books/works/${pending.work.id}`, undefined, s);
    const units: UnitChoice[] = author.works.flatMap((w) => Object.values(w.units).map((u) => ({
      unitId: u!.unitId, label: `${w.title} – ${formatLabel[u!.format]}`, editions: w.id === work.work.id ? work.editions : [],
    })));
    return { pending, units };
  });
  onMount(() => void page.load());

  async function onimport(c: ImportChoice): Promise<string | void> {
    try {
      const o = await api.post<BookImportOutcome>(`books/imports/${id}`, c);
      toasts.push({ message: o.status === 'imported' ? 'Imported' : 'The import is still blocked', detail: o.items?.[0]?.reason, tone: o.status === 'imported' ? 'ok' : 'warn' });
      if (o.status === 'imported') navigate(`/library/books/works/${page.data?.pending.work.id}`);
    } catch (e) {
      return toApiError(e).message;
    }
  }
</script>

{#if page.error}
  <ErrorState title="This import is not waiting any more" code={page.error.label} onretry={() => void page.load()} level={2}>{page.error.message}</ErrorState>
{:else if !page.data}
  <Skeleton lines={6} />
{:else}
  <BookImport pending={page.data.pending} units={page.data.units} {onimport} onclose={() => navigate('/activity/queue')} />
{/if}
