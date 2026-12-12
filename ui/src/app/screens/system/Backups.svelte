<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- System › Backups: archives, the schedule and restore; live via backup events and command progress. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { toApiError } from '../../api/client';
  import type { BackupArchive, BackupList } from '../../api/types';
  import { archivePath, backupsPath, restorePath, downloadErrorText, markRestorePath } from '../../backups';
  import BackupsView, { type BackupAction } from './BackupsView.svelte';

  const { api, live, toasts } = app();
  const list = new Resource((s) => api.get<BackupList>(backupsPath, undefined, s));
  let loadedAt = $state<string | undefined>();
  const reload = async (quiet: boolean) => {
    await list.load(quiet);
    if (!list.error) loadedAt = new Date().toISOString();
  };
  onMount(() => {
    void reload(false);
    return refetchOn(live, ['backup.*', 'command.updated'], () => void reload(true), 300);
  });
  const staleSince = $derived(live.connection === 'offline' ? loadedAt : undefined);

  let starting = $state(false);

  /** Runs one action: toast the outcome, then refresh the list. */
  async function act(run: () => Promise<unknown>, ok: { message: string; detail?: string }, failed: string) {
    try {
      await run();
      toasts.push({ ...ok, tone: 'ok' });
      void reload(true);
    } catch (e) {
      toasts.push({ message: failed, detail: toApiError(e).message, tone: 'error' });
    }
  }

  async function backup() {
    starting = true;
    await act(() => api.post(backupsPath), { message: 'Backup started', detail: 'The new archive shows up here when it is written.' }, 'The backup did not start');
    starting = false;
  }

  /** Asks first whether the download is allowed, so a refusal reads as a toast; then the browser saves the file. */
  async function download(a: BackupArchive) {
    try {
      await api.raw('HEAD', archivePath(a.name), { accept: '*/*' });
    } catch (e) {
      toasts.push({ message: `${a.name} was not downloaded`, detail: downloadErrorText(toApiError(e)), tone: 'error' });
      return;
    }
    const link = document.createElement('a');
    link.href = api.url(archivePath(a.name));
    link.download = a.name;
    link.click();
  }

  const run: Record<BackupAction, (a: BackupArchive) => Promise<void>> = {
    download,
    restore: (a) => act(() => api.post(markRestorePath(a.name)), { message: 'Restore set for the next start', detail: `Restart lootarr to restore ${a.name}.` }, 'The restore was not set'),
    delete: (a) => act(() => api.del(archivePath(a.name)), { message: `${a.name} deleted` }, `${a.name} was not deleted`),
  };
  const cancelRestore = () => act(() => api.del(restorePath), { message: 'Restore cancelled', detail: 'lootarr starts on the current data.' }, 'The restore was not cancelled');
</script>

<BackupsView list={list.data} loading={list.loading && !list.data} error={list.error?.message} errorCode={list.error?.label} onretry={list.retry}
  {starting} {staleSince} onbackup={backup} onaction={(action, a) => void run[action](a)} oncancelrestore={cancelRestore} />
