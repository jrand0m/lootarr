<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  System › Federation (presentation): peers with their shared kinds, last sync and lag; backfill
  progress per peer and kind; peer transfers; offers to get an item from a peer; recent applied
  changes. Data and actions come in
  as props so the screen and its story share it.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Chip from '../../../lib/components/atoms/Chip/Chip.svelte';
  import MediaKindIcon from '../../../lib/components/atoms/MediaKindIcon/MediaKindIcon.svelte';
  import Progress from '../../../lib/components/atoms/Progress/Progress.svelte';
  import Quantity from '../../../lib/components/atoms/Quantity/Quantity.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import StatusDot from '../../../lib/components/atoms/StatusDot/StatusDot.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import PropertyList from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import DataTable, { type Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import Timeline from '../../../lib/components/organisms/Timeline/Timeline.svelte';
  import type { MediaKind } from '../../../lib/tokens';
  import { formatAbsolute } from '../../../lib/format/time';
  import type { FederationChange, FederationExperiment, FederationOffer, FederationPeer, FederationStatus, FederationTransfer } from '../../api/types';
  import {
    experimentBytesText, experimentEndText, experimentItemsText, experimentProgress, experimentSpeedText,
    changeEntry, lagText, peerLabel, lastSyncText, mismatchBanner, offerLabel, offerReasonText, fallbackText, offerTitle, peerHealth, peerStatusText, pendingText,
    sortPeers, transferProgress, transferRateText,
  } from '../../federation';

  interface Props {
    status?: FederationStatus;
    transfers?: FederationTransfer[];
    offers?: FederationOffer[];
    changes?: FederationChange[];
    experiments?: FederationExperiment[];
    loading?: boolean;
    error?: string;
    errorCode?: string;
    onretry?: () => void;
    /** Peer id (or "all") whose sync was just asked for. */
    syncing?: string;
    /** `${itemKey}|${unit}|${peer}` of the offer being accepted. */
    accepting?: string;
    /** `${peer}|${kind}` of the backfill being restarted. */
    restarting?: string;
    onrestart?: (e: FederationExperiment) => void;
    onsync?: (peer?: string) => void;
    onforget?: (peer: FederationPeer) => void;
    onaccept?: (offer: FederationOffer) => void;
    /** Fixed "now" for stories. */
    now?: Date;
  }
  let { status, transfers = [], offers = [], changes = [], experiments = [], loading = false, error, errorCode, onretry, syncing, accepting, restarting, onrestart, onsync, onforget, onaccept, now }: Props = $props();

  const peers = $derived(sortPeers(status?.peers ?? []));
  const node = $derived(status?.node);
  const clock = $derived(now ?? new Date());
  const mismatch = $derived(status ? mismatchBanner(status) : undefined);
  const held = $derived(status?.compactionHeldBy ?? []);
  const description = $derived(status?.enabled && node ? `${node.name} · ${node.mode} mode · ${pendingText(status.pending)}` : undefined);
  let expanded = $state<string[]>([]);
  // Peers start expanded (their actions live in the detail); one the owner collapsed stays collapsed.
  const known = new Set<string>();
  $effect(() => {
    const fresh = (status?.peers ?? []).filter((p) => !known.has(p.id));
    if (!fresh.length) return;
    fresh.forEach((p) => known.add(p.id));
    untrack(() => (expanded = [...expanded, ...fresh.map((p) => p.id)]));
  });
  let forgetting = $state<FederationPeer | undefined>();
  let forgetOpen = $state(false);
  const askForget = (p: FederationPeer) => { forgetting = p; forgetOpen = true; };
  const getLabel = (o: FederationOffer) => offerLabel(o, peerLabel(peers, o.peer));
  const offerKey = (o: FederationOffer) => `${o.itemKey}|${o.unit}|${o.peer}`;
  const dotTone = (p: FederationPeer) => (peerHealth(p) === 'ok' ? 'info' : 'warn');

  const columns: Column<FederationPeer>[] = [
    { id: 'name', label: 'Peer', value: (p) => p.name, phone: 'title' },
    { id: 'kinds', label: 'Shares', width: '9rem', value: (p) => p.kinds.join(', '), phone: 'meta' },
    { id: 'status', label: 'Status', width: '10.5rem', value: (p) => peerHealth(p), phone: 'trailing' },
    { id: 'sync', label: 'Last sync', width: '9rem', value: (p) => p.lastSyncAt, phone: 'hidden' },
    { id: 'lag', label: 'Behind', width: '9rem', value: (p) => lagText(p), phone: 'hidden' },
  ];
  const transferColumns: Column<FederationTransfer>[] = [
    { id: 'title', label: 'Item', value: (t) => t.title, phone: 'title' },
    { id: 'peer', label: 'From', width: '8rem', value: (t) => peerLabel(peers, t.peer), phone: 'meta' },
    { id: 'state', label: 'State', width: '9rem', value: (t) => t.state, phone: 'trailing' },
    { id: 'progress', label: 'Progress', width: '11rem', value: (t) => transferProgress(t), phone: 'hidden' },
    { id: 'rate', label: 'Speed', width: '14rem', value: transferRateText, phone: 'hidden' },
    { id: 'size', label: 'Size', width: '6rem', align: 'end', value: (t) => t.size, phone: 'hidden' },
  ];
  const experimentKey = (e: FederationExperiment) => `${e.peer}|${e.kind}`;
  const experimentColumns: Column<FederationExperiment>[] = [
    { id: 'from', label: 'From', value: (e) => `${peerLabel(peers, e.peer)} · ${e.kind}`, phone: 'title' },
    { id: 'items', label: 'Items', width: '13rem', value: experimentItemsText, phone: 'meta' },
    { id: 'progress', label: 'Progress', width: '11rem', value: experimentProgress, phone: 'hidden' },
    { id: 'bytes', label: 'Data', width: '11rem', value: experimentBytesText, phone: 'hidden' },
    { id: 'speed', label: 'Speed', width: '16rem', value: experimentSpeedText, phone: 'hidden' },
    { id: 'end', label: 'Finish', width: '14rem', value: (e) => experimentEndText(e, clock), phone: 'trailing' },
    { id: 'restart', label: 'Restart', width: '8rem', hideLabel: true, value: () => 'Restart', phone: 'hidden' },
  ];
  const offerColumns: Column<FederationOffer>[] = [
    { id: 'title', label: 'Item', value: offerTitle, phone: 'title' },
    { id: 'why', label: 'Why', width: '18rem', value: offerReasonText, phone: 'meta' },
    { id: 'at', label: 'Offered', width: '8rem', value: (o) => o.createdAt, phone: 'hidden' },
    { id: 'get', label: 'Get', width: '11rem', hideLabel: true, value: getLabel, phone: 'trailing' },
  ];
</script>

{#snippet cell(p: FederationPeer, c: Column<FederationPeer>)}
  {#if c.id === 'name'}
    <span class="name">{p.name}
      {#if p.status === 'syncing'}<StatusDot tone="info" label="Syncing" pulse />{/if}
      {#if node && p.mode !== node.mode}<Chip label="{p.mode} mode" />{/if}
    </span>
  {:else if c.id === 'kinds'}<span class="kinds">{#each p.kinds as k (k)}<MediaKindIcon kind={k as MediaKind} showLabel size="sm" />{/each}</span>
  {:else if c.id === 'status'}<StatusBadge family="health" value={peerHealth(p)} size="sm" />
  {:else if c.id === 'sync'}{#if p.lastSyncAt}<Timestamp value={p.lastSyncAt} now={clock} />{:else}Never{/if}
  {:else}{c.value?.(p)}{/if}
{/snippet}

{#snippet detail(p: FederationPeer)}
  <div class="detail">
    <p class="line">{peerStatusText(p, node!)}. {lastSyncText(p, clock)}.</p>
    <PropertyList density="compact" label="Details for {p.name}" items={[
      { key: 'url', label: 'Address', value: p.url, mono: true },
      { key: 'mode', label: 'Mode', value: p.mode },
      { key: 'protocol', label: 'Protocol', value: p.protocol },
      { key: 'sync', label: 'Last sync', value: p.lastSyncAt ? formatAbsolute(new Date(p.lastSyncAt)) : 'Not yet' },
      { key: 'lag', label: 'Behind', value: lagText(p) },
      { key: 'fallback', label: 'Files from this peer', value: fallbackText(p.fallback) },
    ]} />
    <div class="acts">
      <Button size="sm" icon="refresh" aria-label="Sync now with {p.name}" loading={syncing === p.id} disabled={!!p.paused || p.forgotten} onclick={() => onsync?.(p.id)}>Sync now</Button>
      <Button size="sm" icon="trash" aria-label="Forget peer {p.name}" disabled={p.forgotten} onclick={() => askForget(p)}>Forget peer</Button>
    </div>
  </div>
{/snippet}

{#snippet transferCell(t: FederationTransfer, c: Column<FederationTransfer>)}
  {#if c.id === 'state'}<StatusBadge family="download" value={t.state} size="sm" appearance="plain" />
  {:else if c.id === 'progress'}<Progress label="{t.title} from {peerLabel(peers, t.peer)}" value={transferProgress(t)} size="sm" showValue tone={t.state === 'failed' ? 'error' : t.state === 'stalled' ? 'warn' : 'info'} />
  {:else if c.id === 'size'}<Quantity kind="bytes" value={t.size} />
  {:else}{c.value?.(t)}{/if}
{/snippet}

{#snippet experimentCell(e: FederationExperiment, c: Column<FederationExperiment>)}
  {#if c.id === 'from'}<span class="name"><MediaKindIcon kind={e.kind as MediaKind} size="sm" />{peerLabel(peers, e.peer)}</span>
  {:else if c.id === 'progress'}<Progress label="{e.kind} from {peerLabel(peers, e.peer)}" value={experimentProgress(e)} size="sm" showValue tone={e.finishedAt ? 'ok' : 'info'} />
  {:else if c.id === 'restart'}<Button size="sm" icon="refresh" loading={restarting === experimentKey(e)} aria-label="Restart the {e.kind} backfill from {peerLabel(peers, e.peer)}" onclick={() => onrestart?.(e)}>Restart</Button>
  {:else}{c.value?.(e)}{/if}
{/snippet}

{#snippet offerCell(o: FederationOffer, c: Column<FederationOffer>)}
  {#if c.id === 'at'}<Timestamp value={o.createdAt} now={clock} />
  {:else if c.id === 'get'}<Button size="sm" icon="arrow-down" loading={accepting === offerKey(o)} aria-label="{getLabel(o)}: {offerTitle(o)}" onclick={() => onaccept?.(o)}>{getLabel(o)}</Button>
  {:else}{c.value?.(o)}{/if}
{/snippet}

<ListPage title="Federation" {description} rows={peers} {columns} rowKey={(p) => p.id} {cell} expand={detail} bind:expanded noun="peer"
  {loading} {error} {errorCode} {onretry}>
  {#snippet actions()}
    {#if status?.enabled && peers.length}<Button icon="refresh" loading={syncing === 'all'} onclick={() => onsync?.()}>Sync now</Button>{/if}
  {/snippet}
  {#snippet banner()}
    {#if mismatch}<Banner tone="warn" icon="alert-triangle" title="Modes differ">{mismatch}</Banner>{/if}
    {#if held.length}<Banner tone="info" title="Old changes are kept">{held.join(', ')} still {held.length === 1 ? 'has' : 'have'} changes to fetch, so lootarr keeps the history {held.length === 1 ? 'it needs' : 'they need'}.</Banner>{/if}
  {/snippet}
  {#snippet empty()}
    {#if status && !status.enabled}
      <EmptyState title="Federation is off" icon="plug">Add a node name and your peers to the configuration to share your library with other lootarr nodes.</EmptyState>
    {:else}
      <EmptyState title="No peers yet" icon="plug">Add a peer to the configuration. It shows up here as soon as it says hello.</EmptyState>
    {/if}
  {/snippet}
</ListPage>

{#if status?.enabled && peers.length}
  {#if experiments.length}
    <section class="section" aria-labelledby="fed-backfill">
      <div class="head"><h2 id="fed-backfill">Backfill</h2><p>Items fetched from each peer since the backfill started, and how fast. Restart sets the clock to now.</p></div>
      <DataTable rows={experiments} columns={experimentColumns} rowKey={experimentKey} cell={experimentCell} label="Backfill from peers" height="auto" density="compact" noun="backfill" />
    </section>
  {/if}

  {#if transfers.length}
    <section class="section" aria-labelledby="fed-transfers">
      <div class="head"><h2 id="fed-transfers">Transfers</h2><p>Items coming from a peer.</p></div>
      <DataTable rows={transfers} columns={transferColumns} rowKey={(t) => `${t.downloadId}`} cell={transferCell} label="Peer transfers" height="auto" density="compact" noun="transfer" />
    </section>
  {/if}

  {#if offers.length}
    <section class="section" aria-labelledby="fed-offers">
      <div class="head"><h2 id="fed-offers">Offers</h2><p>Items a peer has that you can get from it right away.</p></div>
      <DataTable rows={offers} columns={offerColumns} rowKey={offerKey} cell={offerCell} label="Offers from peers" height="auto" density="compact" noun="offer" />
    </section>
  {/if}

  <section class="section" aria-labelledby="fed-changes">
    <div class="head"><h2 id="fed-changes">Recent changes</h2><p>What peers sent and lootarr applied.</p></div>
    <Timeline label="Recent federation changes" entries={changes.map(changeEntry)} emptyTitle="No changes from peers yet" limit={20} now={clock} />
  </section>
{/if}

<ConfirmDialog bind:open={forgetOpen} title="Forget {forgetting?.name ?? 'this peer'}?" confirmLabel="Forget peer"
  consequences={['This node stops syncing with the peer.', 'Items already shared stay in your library.']}
  undoable="The peer shows up again as soon as it says hello." onconfirm={() => forgetting && onforget?.(forgetting)} oncancel={() => (forgetOpen = false)} />

<style>
  .name { display: inline-flex; align-items: center; gap: var(--space-2); flex-wrap: wrap; }
  .kinds { display: inline-flex; gap: var(--space-2); flex-wrap: wrap; }
  .section { display: grid; gap: var(--space-3); margin-top: var(--space-6); }
  .head { display: grid; gap: var(--space-1); }
  .head h2 { font-size: var(--text-lg); line-height: var(--leading-tight); }
  .head p { font-size: var(--text-md); color: var(--ink-muted); }
  .detail { display: grid; gap: var(--space-3); max-width: 48rem; }
  .line { font-size: var(--text-md); color: var(--ink); }
  .acts { display: flex; gap: var(--space-3); align-items: center; flex-wrap: wrap; }
</style>
