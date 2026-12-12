<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Library › Recycle area: get replaced or deleted files back, or purge them now; live via file and rule events. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { toApiError } from '../../api/client';
  import type { PurgeResult, RecycledFile, RecycleSummary, RestoreResult } from '../../api/types';
  import { purgeSummary, restoreToast } from '../../recycle';
  import { batches } from '../../unmapped';
  import RecycleView from './RecycleView.svelte';

  const { api, live, toasts } = app();
  const PAGE = 200;

  let rows = $state<RecycledFile[]>([]);
  let cursor = $state<string | undefined>();
  let loadingMore = $state(false);
  let loadedAt = $state<Date | undefined>();
  let busy = $state(false);
  let selected = $state<string[]>([]);
  const first = new Resource(async (s) => {
    const p = await api.page<RecycledFile>('library/recycle', undefined, PAGE, undefined, s);
    rows = p.items;
    cursor = p.nextCursor;
    loadedAt = new Date();
    return p;
  });
  const summary = new Resource((s) => api.get<RecycleSummary>('library/recycle/summary', undefined, s));
  const reload = (quiet: boolean) => { void first.load(quiet); void summary.load(quiet); };
  async function more() {
    if (!cursor || loadingMore) return;
    loadingMore = true;
    try {
      const p = await api.page<RecycledFile>('library/recycle', cursor, PAGE);
      rows = [...rows, ...p.items];
      cursor = p.nextCursor;
    } finally {
      loadingMore = false;
    }
  }
  onMount(() => {
    reload(false);
    return refetchOn(live, ['file.deleted', 'file.restored', 'rule.acted', 'rule.undone'], () => reload(true), 500);
  });

  async function restore(row: RecycledFile, replace: boolean): Promise<'occupied' | void> {
    busy = true;
    try {
      const res = await api.post<RestoreResult>(`library/recycle/${row.id}/restore`, { replace });
      const t = restoreToast(res);
      const undo = t.undo;
      toasts.push({ message: t.message, detail: t.detail, tone: 'ok', onundo: undo ? () => void restore({ ...row, id: undo }, true) : undefined });
      reload(true);
    } catch (e) {
      const err = toApiError(e);
      if (err.code === 'occupied' && !replace) return 'occupied';
      toasts.push({ message: "Couldn't restore the file", detail: err.message, tone: 'error' });
    } finally {
      busy = false;
    }
  }

  async function purge(list: RecycledFile[]) {
    busy = true;
    const results: PurgeResult[] = [];
    try {
      for (const ids of batches(list.map((r) => r.id))) {
        results.push(...(await api.post<{ results: PurgeResult[] }>('library/recycle/purge', { ids })).results);
      }
      toasts.push(purgeSummary(results));
    } catch (e) {
      toasts.push({ message: "Couldn't purge the files", detail: toApiError(e).message, tone: 'error' });
    } finally {
      busy = false;
      reload(true);
    }
  }
</script>

<RecycleView {rows} summary={summary.data} loading={first.loading && !first.data} error={first.data ? undefined : first.error?.message}
  errorCode={first.error?.label} onretry={first.retry} hasMore={!!cursor} {loadingMore} onloadmore={more}
  staleSince={first.error && first.data ? loadedAt : undefined} offline={live.connection === 'offline'} bind:selected {busy}
  onrestore={restore} onpurge={purge} />
