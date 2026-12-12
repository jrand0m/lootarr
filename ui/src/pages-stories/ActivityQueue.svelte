<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Activity › Queue. Table on desktop, queue cards on phones;
     kill → confirm → toast with undo; rows in client queue order, "Downplay the stalled" → result
     toast, downplayed badge and the new order; the State column sorts A to Z, Z to A, or grouped.
     Stuck downloads say why and offer Assign (single dialog, or bulk for a selection). -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import ListPage from '../lib/components/templates/ListPage/ListPage.svelte';
  import Button from '../lib/components/atoms/Button/Button.svelte';
  import Checkbox from '../lib/components/atoms/Checkbox/Checkbox.svelte';
  import Countdown from '../lib/components/atoms/Countdown/Countdown.svelte';
  import MediaKindIcon from '../lib/components/atoms/MediaKindIcon/MediaKindIcon.svelte';
  import Progress from '../lib/components/atoms/Progress/Progress.svelte';
  import Quantity from '../lib/components/atoms/Quantity/Quantity.svelte';
  import StatusBadge from '../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import EmptyState from '../lib/components/molecules/EmptyState/EmptyState.svelte';
  import QueueCard, { type QueueAction, type QueueCardData } from '../lib/components/molecules/QueueCard/QueueCard.svelte';
  import ConfirmDialog, { type ConfirmChoice } from '../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import AssignDialog from '../lib/components/organisms/AssignDialog/AssignDialog.svelte';
  import BulkAssignDialog from '../lib/components/organisms/BulkAssignDialog/BulkAssignDialog.svelte';
  import AttentionLine from '../lib/components/molecules/AttentionLine/AttentionLine.svelte';
  import UntrackedDownloads from '../lib/components/organisms/UntrackedDownloads/UntrackedDownloads.svelte';
  import { attentions, bulkApplied, bulkPreview, kinds, movieOptions, tvOptions, untrackedItems } from '../lib/storybook/assign-fixtures';
  import type { Column, SortState } from '../lib/components/organisms/DataTable/DataTable.svelte';
  import type { ActionItem } from '../lib/components/molecules/ActionMenu/ActionMenu.svelte';
  import { ToastQueue } from '../lib/toast/toasts.svelte';
  import { formatDuration } from '../lib/format/quantity';
  import { downloads as fixture, NOW } from '../lib/storybook/fixtures';
  import { downplayBlocked, downplayNotice } from '../app/downplay';
  import { queueRows } from '../app/queuesort';
  import type { DownplayResult, QueueOrder } from '../app/api/types';

  interface Props {
    empty?: boolean;
    killOpen?: boolean;
    toastShown?: boolean;
    /** Show the screen right after "Downplay the stalled" ran. */
    downplayed?: boolean;
    /** No download client keeps a queue lootarr can reorder. */
    noQueue?: boolean;
    /** Open sorted by State in this mode, with a few more downloads (failed, waiting, completed). */
    stateSort?: SortState['direction'];
    /** Add downloads lootarr will not process on its own (migrated from another app). */
    stuck?: boolean;
    /** Open the assign dialog on the first stuck download. */
    assignOpen?: boolean;
    /** Open the bulk assign dialog on the stuck downloads. */
    bulkOpen?: boolean;
    /** Show the downloads lootarr does not track, expanded. */
    untrackedOpen?: boolean;
    /** Open the assign dialog to adopt an untracked download. */
    adoptOpen?: boolean;
  }
  let { empty = false, killOpen = false, toastShown = false, downplayed = false, noQueue = false, stateSort, stuck = false, assignOpen = false, bulkOpen = false, untrackedOpen = false, adoptOpen = false }: Props = $props();

  const toasts = new ToastQueue();
  const waiting: QueueCardData = { id: 'q6', title: 'Low Tide', kind: 'tv', subtitle: 'S01E04 · Slack Water', state: 'queued', progress: 0, size: 1.4e9, downloaded: 0, href: '#/activity/queue/harbourbox/q6' };
  const positionsBefore: QueueOrder = { clients: [{ downloader: 'harbourbox', queue: true }],
    items: [{ id: 'q1', position: 1 }, { id: 'q2', position: 2 }, { id: 'q6', position: 3 }, { id: 'q4', position: 4 },
      { id: 'q10', position: 5 }, { id: 'q8', position: 6 }] as unknown as QueueOrder['items'] };
  const positionsAfter: QueueOrder = { clients: positionsBefore.clients,
    items: [{ id: 'q6', position: 1 }, { id: 'q1', position: 2 }, { id: 'q4', position: 3 }, { id: 'q2', position: 187, downplayed: true }] as unknown as QueueOrder['items'] };
  const ran: DownplayResult = { dryRun: false, thresholdKiB: 500, downplayed: 1, promoted: 1, clients: [{ downloader: 'harbourbox',
    downplayed: [{ id: 2, title: 'The Long Haul', speed: 0, position: 2 }], promoted: [{ id: 6, title: 'Low Tide', speed: 0, position: 3 }] }] };

  const more: QueueCardData[] = [
    { id: 'q7', title: 'Northern Pier', kind: 'movie', subtitle: '2023 · WEB-DL 2160p', state: 'failed', reason: 'client removed it', progress: 0.12, size: 9.8e9 },
    { id: 'q8', title: 'Saltmarsh', kind: 'tv', subtitle: 'S03E01 · Low Water', state: 'queued', progress: 0, size: 2.2e9, downloaded: 0 },
    { id: 'q9', title: 'Tidewater', kind: 'music', subtitle: 'Album · 9 tracks · FLAC', state: 'completed', progress: 1, size: 4.1e8 },
    { id: 'q10', title: 'Breakwater', kind: 'movie', subtitle: '2025 · WEB-DL 1080p', state: 'downloading', progress: 0.64, size: 5.6e9, speed: 3.4e6, eta: 520 },
  ];
  const stuckRows: QueueCardData[] = [
    { id: 's1', title: 'Harbour.Lights.S02.1080p.WEB-DL.DDP5.1.H.264-GRP', kind: 'tv', state: 'import-blocked', reason: 'download has no linked series', progress: 1, size: 21e9, attention: attentions.unlinked },
    { id: 's2', title: 'Dockside.2026.2160p.WEB-DL.DV.HDR10.H.265-GRP', kind: 'movie', state: 'completed', progress: 1, size: 18.2e9, attention: attentions.foreign },
    { id: 's3', title: 'Tidewater - Low Water Mark (2024) [FLAC]', kind: 'music', state: 'queued', progress: 0.4, size: 4.1e8, attention: attentions.shadow },
  ];
  // svelte-ignore state_referenced_locally
  const withStuck = stuck || assignOpen || bulkOpen || untrackedOpen || adoptOpen;
  // svelte-ignore state_referenced_locally
  let adopting = $state(adoptOpen);
  const adoptOptions = { ...movieOptions, download: 0, title: untrackedItems[0].name, category: 'movies', attention: untrackedItems[0].attention };
  // svelte-ignore state_referenced_locally
  let rows = $state<QueueCardData[]>(empty ? [] : [...(withStuck ? stuckRows : []), ...fixture, waiting, ...(stateSort ? more : [])].map((d) => ({ ...d })));
  // svelte-ignore state_referenced_locally
  let assigning = $state(assignOpen);
  // svelte-ignore state_referenced_locally
  let bulking = $state(bulkOpen);
  const needYou = $derived(rows.filter((r) => r.attention).length);
  const description = $derived(`${rows.length} downloads · 12.4 MB/s${needYou ? ` · ${needYou} need you` : ''}`);
  // svelte-ignore state_referenced_locally
  let order = $state<QueueOrder>(noQueue ? { items: [], clients: [{ downloader: 'harbourbox', queue: false, reason: 'no queue' }] } : positionsBefore);
  // svelte-ignore state_referenced_locally
  let sort = $state<SortState>(stateSort ? { column: 'state', direction: stateSort } : { column: 'position', direction: 'asc' });
  let downplaying = $state(false);
  const shown = $derived(queueRows(rows, order, () => 'harbourbox', sort));
  const blocked = $derived(downplayBlocked(order));

  function runDownplay(keep = false) {
    order = positionsAfter;
    const low = rows.find((r) => r.id === 'q6');
    if (low) { low.state = 'downloading'; low.speed = 2.1e6; low.eta = 650; }
    const stalled = rows.find((r) => r.id === 'q2');
    if (stalled) { stalled.state = 'queued'; stalled.reason = undefined; stalled.rule = undefined; }
    toasts.push({ ...downplayNotice(ran), duration: keep ? 0 : 6_000 });
  }
  // svelte-ignore state_referenced_locally
  if (downplayed) runDownplay(true);
  // svelte-ignore state_referenced_locally
  let target = $state<QueueCardData | undefined>(killOpen ? fixture[1] : undefined);
  // svelte-ignore state_referenced_locally
  let confirmOpen = $state(killOpen);
  let deleteFiles = $state(false);

  let narrow = $state(typeof matchMedia === 'function' && matchMedia('(width < 48rem)').matches);
  $effect(() => {
    const mq = matchMedia('(width < 48rem)');
    const on = () => (narrow = mq.matches);
    mq.addEventListener('change', on);
    return () => mq.removeEventListener('change', on);
  });

  const killChoices: ConfirmChoice[] = [
    { value: 'research', label: 'Blocklist and search again', description: 'Best when the release itself is bad.',
      consequences: ['Blocklists this release so it is never grabbed again', 'Searches for another release now'] },
    { value: 'remove', label: 'Just remove', description: 'The item goes back to Wanted; nothing is blocklisted.' },
  ];

  function killed(d: QueueCardData, choice: string | undefined, keep = false) {
    const index = rows.findIndex((r) => r.id === d.id);
    rows = rows.filter((r) => r.id !== d.id);
    toasts.push({
      message: choice === 'research' ? `Killed ${d.title} and blocklisted the release` : `Removed ${d.title} from the queue`,
      detail: choice === 'research' ? 'Searching for another release now.' : deleteFiles ? 'Downloaded files deleted.' : 'Downloaded files kept.',
      onundo: () => { rows.splice(Math.max(0, index), 0, d); },
      duration: keep ? 0 : 10_000,
    });
  }
  // svelte-ignore state_referenced_locally
  if (toastShown) killed(fixture[1], 'research', true);

  function act(action: QueueAction | string, id: string) {
    const d = rows.find((r) => r.id === id);
    if (!d) return;
    if (action === 'kill') { target = d; deleteFiles = false; confirmOpen = true; }
    else if (action === 'assign') assigning = true;
    else if (action === 'pause' || action === 'resume') d.paused = action === 'pause';
  }

  const columns: Column<QueueCardData>[] = [
    { id: 'position', label: 'Queue', width: '4.5rem', align: 'end', sortable: true, value: (r) => (r.position ? `#${r.position}` : '—'), phone: 'hidden' },
    { id: 'title', label: 'Title', value: (r) => r.title, phone: 'title' },
    { id: 'state', label: 'State', width: '13rem', sortable: true, natural: 'grouped', value: (r) => r.state },
    { id: 'progress', label: 'Progress', width: '8rem', value: (r) => r.progress },
    { id: 'size', label: 'Size', width: '5rem', align: 'end', value: (r) => r.size },
    { id: 'speed', label: 'Speed · left', width: '8rem', align: 'end', value: (r) => r.speed },
    { id: 'rule', label: 'Rule', width: '9.5rem', value: (r) => r.rule?.action },
  ];
  const rowActions = (r: QueueCardData): ActionItem[] => [
    ...(r.attention?.assignable ? [{ id: 'assign', label: 'Assign…', icon: 'link', group: 'assign' } satisfies ActionItem] : []),
    r.paused ? { id: 'resume', label: 'Resume', icon: 'play' } : { id: 'pause', label: 'Pause', icon: 'pause', hint: 'P' },
    { id: 'top', label: 'Move to top', icon: 'chevron-up', group: 'order', hint: 'Shift+Home' },
    { id: 'replace', label: 'Replace with another release…', icon: 'swap', group: 'replace', hint: 'R' },
    { id: 'replace-lower', label: 'Replace with lower resolution…', icon: 'lower', group: 'replace', hint: 'L' },
    { id: 'kill', label: 'Kill download…', icon: 'trash', danger: true, group: 'kill', hint: 'Del' },
  ];
  const tone = (r: QueueCardData) => (r.paused ? 'neutral' : r.state === 'stalled' ? 'warn' : r.state === 'import-blocked' ? 'error' : 'info');
</script>

{#snippet cell(r: QueueCardData, c: Column<QueueCardData>)}
  {#if c.id === 'position'}<span class="num">{r.position ? `#${r.position}` : '—'}</span>
  {:else if c.id === 'title'}
    <span class="title"><MediaKindIcon kind={r.kind} /><span class="t"><a href={r.href}>{r.title}</a>{#if r.subtitle}<span class="sub">{r.subtitle}</span>{/if}{#if r.attention}<AttentionLine attention={r.attention} title={r.title} compact onassign={() => (assigning = true)} />{/if}</span></span>
  {:else if c.id === 'state'}
    <span class="state"><StatusBadge family="download" value={r.state} detail={r.reason} size="sm" />{#if r.paused}<StatusBadge family="downloadModifier" value="paused" size="sm" />{/if}{#if r.downplayed}<StatusBadge family="downloadModifier" value="downplayed" size="sm" />{/if}</span>
  {:else if c.id === 'progress'}
    {#if r.progress !== undefined}<Progress label="Progress of {r.title}" value={r.progress} size="sm" showValue tone={tone(r)} />{:else}—{/if}
  {:else if c.id === 'size'}{#if r.size}<Quantity kind="bytes" value={r.size} />{:else}—{/if}
  {:else if c.id === 'speed'}{#if r.speed && !r.paused}<Quantity kind="speed" value={r.speed} />{#if r.eta !== undefined && r.state === 'downloading'}<span class="eta">{` · ${formatDuration(r.eta)}`}</span>{/if}{:else}—{/if}
  {:else if c.id === 'rule'}
    {#if r.rule}<Countdown to={r.rule.at} action={r.rule.dryRun ? `Dry run: ${r.rule.action}` : r.rule.action} tone="warn" now={NOW} />{:else}—{/if}
  {/if}
{/snippet}

{#snippet downplayButton()}
  <span class="downplay">
    <Button icon="sort" loading={downplaying} disabled={!!blocked} aria-describedby={blocked ? 'downplay-why' : undefined} onclick={() => runDownplay()}>Downplay the stalled</Button>
    {#if blocked}<span class="why" id="downplay-why">{blocked}</span>{/if}
  </span>
{/snippet}

{#snippet emptyQueue()}
  <EmptyState title="Nothing downloading" icon="arrow-down" level={2}>
    The last feed sync ran 6 minutes ago and found nothing new to grab. New grabs show up here as soon as they are sent.
    {#snippet actions()}<Button icon="rss">Sync feeds now</Button>{/snippet}
  </EmptyState>
{/snippet}

<Shell path="/activity/queue" {toasts}>
  {#if narrow}
    <div class="phone">
      <header class="head"><h1>Queue</h1><p class="desc">{description}</p>{#if rows.length}{@render downplayButton()}{/if}</header>
      {#if rows.length}
        <div class="cards">{#each shown as d (d.id)}<QueueCard download={d} onaction={act} now={NOW} />{/each}</div>
      {:else}
        {@render emptyQueue()}
      {/if}
      {@render untrackedList()}
    </div>
  {:else}
    <ListPage title="Queue" {description} rows={shown} {columns} rowKey={(r) => r.id} {cell} {rowActions}
      onaction={(a, r) => act(a, r.id)} noun="download" selectable bind:sort empty={emptyQueue}>
      {#snippet actions()}{#if rows.length}{@render downplayButton()}{/if}<Button icon="pause">Pause all</Button>{/snippet}
      {#snippet bulkActions(keys)}
        <Button size="sm" icon="pause">Pause {keys.length}</Button>
        <Button size="sm" icon="trash">Kill {keys.length}…</Button>
        <Button size="sm" icon="link" onclick={() => (bulking = true)}>Assign {keys.length}…</Button>
      {/snippet}
    </ListPage>
    <div class="untracked">{@render untrackedList()}</div>
  {/if}

  <AssignDialog bind:open={adopting} options={adoptOptions} allowUnlinked={false}
    onsubmit={async () => { adopting = false; toasts.push({ message: `Assigned ${adoptOptions.title}`, detail: 'Filed under “movies” and linked to 1 item; lootarr tracks it now and imports it once it is complete', tone: 'ok' }); return { id: 77, status: 'assigned', links: [], message: '' }; }} />

  <AssignDialog bind:open={assigning} options={tvOptions}
    onsubmit={async (x) => { assigning = false; toasts.push({ message: `Assigned ${tvOptions.title}`, detail: 'Filed under “tv” and linked to 10 items; import started', tone: 'ok' }); return { id: x.target.id, status: 'assigned', links: [], message: '' }; }} />
  {#if bulking}
    <BulkAssignDialog bind:open={bulking} kinds={kinds} kind="movie" downloads={stuckRows.map((r, i) => ({ id: 41 + i, title: r.title }))}
      onpreview={() => Promise.resolve(bulkPreview.slice(0, 3))} onapply={() => Promise.resolve(bulkApplied.slice(0, 3))} onreview={() => { bulking = false; assigning = true; }} />
  {/if}

  {#if target}
    <ConfirmDialog bind:open={confirmOpen} title="Kill {target.title}{target.subtitle ? ` · ${target.subtitle}` : ''}?"
      consequences={['Removes the download from Harbour box', deleteFiles ? 'Deletes the files downloaded so far' : 'Keeps the files downloaded so far']}
      choices={killChoices} confirmLabel="Kill download" undoable="You can undo this for 10 seconds, or from History for 30 days."
      onconfirm={(choice) => { const d = target!; confirmOpen = false; killed(d, choice); }} oncancel={() => (confirmOpen = false)}>
      <Checkbox bind:checked={deleteFiles} label="Also delete downloaded files" />
    </ConfirmDialog>
  {/if}
</Shell>

{#snippet untrackedList()}
  {#if withStuck}<UntrackedDownloads items={untrackedItems} open={untrackedOpen} onassign={() => (adopting = true)} />{/if}
{/snippet}

<style>
  .title { display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
  .t { display: grid; min-width: 0; }
  .t a, .sub { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .t a { color: var(--ink); text-decoration: none; font-weight: var(--weight-medium); }
  .t a:hover { text-decoration: underline; }
  .sub { font-size: var(--text-xs); color: var(--ink-muted); }
  .eta { color: var(--ink-muted); }
  .state { display: flex; gap: var(--space-1); min-width: 0; overflow: hidden; }
  .phone { display: grid; gap: var(--space-4); }
  .untracked { margin-block-start: var(--space-4); }
  .head { display: grid; gap: var(--space-1); }
  h1 { font-size: var(--text-xl); line-height: var(--leading-tight); }
  .desc { color: var(--ink-muted); font-size: var(--text-md); }
  .cards { display: grid; gap: var(--space-3); }
  .downplay { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-2); }
  .why { max-width: 24rem; font-size: var(--text-sm); color: var(--ink-muted); }
</style>
