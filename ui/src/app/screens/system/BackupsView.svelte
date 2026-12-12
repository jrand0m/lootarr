<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  System › Backups (presentation): the archives newest first with a running backup on top, the
  schedule as configured, the restore state, and the confirmations for download, restore and
  delete. Data and actions come in as props so the screen and its story share it.
-->
<script lang="ts">
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Progress from '../../../lib/components/atoms/Progress/Progress.svelte';
  import Quantity from '../../../lib/components/atoms/Quantity/Quantity.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import PropertyList, { type Property } from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import type { Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import { formatAbsolute, formatUntil } from '../../../lib/format/time';
  import { formatBytes } from '../../../lib/format/quantity';
  import type { BackupArchive, BackupList } from '../../api/types';
  import {
    archiveActions, deleteConfirm, downloadConfirm, emptyHint, isNewest, kindLabel, kindTone, progressText, restoreConfirm, restoreNote, scheduleText,
    type ConfirmText,
  } from '../../backups';

  export type BackupAction = 'download' | 'restore' | 'delete';

  interface Props {
    list?: BackupList;
    loading?: boolean;
    error?: string;
    errorCode?: string;
    onretry?: () => void;
    /** "Back up now" was just pressed. */
    starting?: boolean;
    /** Live updates stopped; the time this list was loaded. */
    staleSince?: string;
    onbackup?: () => void;
    onaction?: (action: BackupAction, archive: BackupArchive) => void;
    oncancelrestore?: () => void;
    /** Opens a confirmation at mount (stories). */
    ask?: { action: BackupAction; name: string };
    /** Fixed "now" for stories. */
    now?: Date;
  }
  let { list, loading = false, error, errorCode, onretry, starting = false, staleSince, onbackup, onaction, oncancelrestore, ask, now }: Props = $props();

  /** Key of the row that stands for a backup being written. */
  const RUNNING = '';
  const clock = $derived(now ?? new Date());
  const archives = $derived(list?.archives ?? []);
  const command = $derived(list?.command);
  const running = $derived(command?.state === 'running');
  const rows = $derived<BackupArchive[]>(running && command
    ? [{ name: RUNNING, kind: 'manual', createdAt: command.startedAt, sizeBytes: 0, restorable: false, pendingRestore: true }, ...archives]
    : archives);
  const note = $derived(restoreNote(list?.restore));
  const description = $derived(list ? `${archives.length} ${archives.length === 1 ? 'backup' : 'backups'} · ${formatBytes(archives.reduce((n, a) => n + a.sizeBytes, 0))} · ${formatBytes(list.freeBytes)} free` : undefined);

  const schedule = $derived.by((): Property[] => {
    const s = list?.schedule;
    if (!s) return [];
    const managed = (key: string) => ({ key, kind: s.source });
    const items: Property[] = [{ key: 'schedule', label: 'Schedule', value: scheduleText(s), managed: managed(s.intervalKey) }];
    if (s.enabled) items.push({ key: 'keep', label: 'Kept', value: `The newest ${s.keep} scheduled`, managed: managed(s.keepKey) });
    if (s.enabled && s.nextRun) items.push({ key: 'next', label: 'Next backup', value: formatUntil(new Date(s.nextRun), clock) });
    return items;
  });

  // svelte-ignore state_referenced_locally
  let asking = $state<{ action: BackupAction; archive: BackupArchive } | undefined>(ask && findAsk(ask));
  // svelte-ignore state_referenced_locally
  let open = $state(!!asking);
  function findAsk(a: { action: BackupAction; name: string }) {
    const archive = list?.archives.find((x) => x.name === a.name);
    return archive && { action: a.action, archive };
  }
  const confirmText = (a: { action: BackupAction; archive: BackupArchive }): ConfirmText =>
    a.action === 'download' ? downloadConfirm(a.archive) : a.action === 'restore' ? restoreConfirm(a.archive) : deleteConfirm(a.archive, isNewest(archives, a.archive));
  const text = $derived(asking && confirmText(asking));
  const choose = (action: string, archive: BackupArchive) => {
    asking = { action: action as BackupAction, archive };
    open = true;
  };
  const actionsFor = (a: BackupArchive) => (a.name === RUNNING ? archiveActions(a).map((x) => ({ ...x, disabled: true })) : archiveActions(a));

  const columns: Column<BackupArchive>[] = [
    { id: 'created', label: 'Created', value: (a) => a.name, phone: 'title' },
    { id: 'kind', label: 'Kind', width: '10rem', value: (a) => kindLabel(a.kind), phone: 'trailing' },
    { id: 'size', label: 'Size', width: '7rem', align: 'end', value: (a) => a.sizeBytes, phone: 'meta' },
    { id: 'version', label: 'Version', width: '7rem', value: (a) => a.lootarrVersion ?? '', phone: 'hidden' },
  ];
</script>

{#snippet cell(a: BackupArchive, c: Column<BackupArchive>)}
  {#if a.name === RUNNING && command}
    {#if c.id === 'created'}<Progress label="Backing up" value={command.progress} size="sm" showValue />
    {:else if c.id === 'kind'}<StatusBadge label="Backing up" tone="info" size="sm" />{/if}
  {:else if c.id === 'created'}
    <span class="created"><Timestamp value={a.createdAt} now={clock} /><span class="file">{a.name}</span></span>
  {:else if c.id === 'kind'}<StatusBadge label={kindLabel(a.kind)} tone={kindTone(a.kind)} size="sm" />
  {:else if c.id === 'size'}<Quantity kind="bytes" value={a.sizeBytes} />
  {:else}{c.value?.(a)}{/if}
{/snippet}

<ListPage title="Backups" {description} {rows} {columns} rowKey={(a) => a.name || 'running'} {cell} rowActions={actionsFor} onaction={choose}
  noun="backup" {loading} {error} {errorCode} {onretry} height="auto">
  {#snippet actions()}
    <Button variant="primary" icon="download" loading={starting || running} disabled={!list} onclick={() => onbackup?.()}>Back up now</Button>
  {/snippet}
  {#snippet banner()}
    {#if staleSince}<Banner preset="stale">Last updated {formatAbsolute(new Date(staleSince))}; the list refreshes once lootarr answers again.</Banner>{/if}
    <Banner tone="warn" icon="alert-triangle" title="Backups hold every secret">Backups hold the secret key, so anyone with an archive can read every password and API key lootarr stores. Keep them as safe as the data folder.</Banner>
    {#if note}
      <Banner tone={note.tone} title={note.title} live>
        {note.text}
        {#snippet actions()}{#if note.cancel}<Button size="sm" onclick={() => oncancelrestore?.()}>Cancel restore</Button>{/if}{/snippet}
      </Banner>
    {/if}
    {#if command && !running}<p class="outcome" role="status">{progressText(command)}</p>{/if}
    {#if schedule.length}<PropertyList label="Backup schedule" density="compact" items={schedule} />{/if}
  {/snippet}
  {#snippet empty()}
    <EmptyState title="No backups yet" icon="tray">{list ? emptyHint(list.schedule, clock) : ''}</EmptyState>
  {/snippet}
</ListPage>

{#if text && asking}
  <ConfirmDialog bind:open title={text.title} consequences={text.consequences} confirmLabel={text.confirmLabel} undoable={text.undoable}
    variant={asking.action === 'delete' ? 'danger' : 'primary'}
    onconfirm={() => asking && onaction?.(asking.action, asking.archive)} oncancel={() => (open = false)} />
{/if}

<style>
  .created { display: grid; gap: var(--space-1); min-width: 0; }
  .file { font-family: var(--font-mono); font-size: var(--text-sm); color: var(--ink-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .outcome { font-size: var(--text-sm); color: var(--ink-muted); }
</style>
