<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Activity › Torrents: what lootarr keeps of every torrent in the download clients, in three tabs.
  Cleanup clears a client group by group: each group shows its counts, Review lists its members,
  Remove confirms the exact count (a group that changed meanwhile is shown again with the new
  count) and the outcome of every torrent lands in a results table. Archive lists every torrent
  ever seen with its magnet, re-download and forget. Offers lists re-downloads lootarr proposes
  for library files that went missing. A banner names clients that cannot report their torrents.
-->
<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Quantity from '../../../lib/components/atoms/Quantity/Quantity.svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import CleanupGroup from '../../../lib/components/molecules/CleanupGroup/CleanupGroup.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import SegmentedControl from '../../../lib/components/molecules/SegmentedControl/SegmentedControl.svelte';
  import Tabs from '../../../lib/components/molecules/Tabs/Tabs.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import DataTable, { type Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import TorrentArchiveTable from '../../../lib/components/organisms/TorrentArchiveTable/TorrentArchiveTable.svelte';
  import { currentRoute, replaceParams } from '../../../lib/route/hash';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { toApiError } from '../../api/client';
  import type { CleanupGroup as Group, CleanupMember, CleanupView, CleanupOutcome, RepeatEntry, TorrentOffer, TorrentRecord } from '../../api/types';
  import {
    answerOffer, archiveRow, cleanupConsequences, cleanupGroupCopy, cleanupNotice, confirmCleanup, forgetTorrent, lifecycleClients, loadArchive, loadCleanup,
    loadDownloaders, loadMagnet, loadOffers, loadRepeats, redownload, redownloadNotice, repeatGroupLabel, repeatSummary, unsupportedBanner, type ArchiveFilter,
  } from '../../torrents';

  const { api, live, toasts } = app();

  // ── tabs (?tab= in the URL; Cleanup is the default) ─────────────────────────
  const tabIds = ['cleanup', 'repeats', 'archive', 'offers'];
  let tab = $state(untrack(() => { const t = currentRoute().params.get('tab'); return t && tabIds.includes(t) ? t : 'cleanup'; }));
  function ontab(id: string) {
    if (id === 'repeats') void repeats.load();
    const p = currentRoute().params;
    if (id === 'cleanup') p.delete('tab'); else p.set('tab', id);
    replaceParams(p);
  }

  // ── clients ────────────────────────────────────────────────────────────────
  const clients = new Resource((s) => loadDownloaders(api, s));
  const covered = $derived(lifecycleClients(clients.data ?? []));
  const unsupported = $derived(clients.data ? unsupportedBanner(clients.data) : undefined);
  let clientKey = $state<string>();
  const client = $derived(covered.find((c) => c.key === clientKey) ?? covered[0]);
  const clientName = $derived(client?.name || client?.key || 'the client');

  // ── cleanup ────────────────────────────────────────────────────────────────
  const cleanup = new Resource((s) => (client ? loadCleanup(api, client.key, false, s) : Promise.resolve(undefined)));
  let checkingNow = $state(false);
  $effect(() => {
    void client?.key;
    untrack(() => { if (client) void cleanup.load(); });
  });
  async function checkNow() {
    if (!client) return;
    checkingNow = true;
    try {
      cleanup.data = await loadCleanup(api, client.key, true);
    } catch (e) {
      toasts.push({ message: 'The check did not run', detail: toApiError(e).message, tone: 'error' });
    } finally {
      checkingNow = false;
    }
  }
  const groups = $derived(cleanup.data?.groups ?? []);
  /** " · 12 still being compared with the library · left out: 4 kept seeding, 1 on hold" after "Checked 5m ago". */
  const cleanupMeta = (v: CleanupView) => [
    v.checking ? `${v.checking} still being compared with the library` : '',
    v.excluded.keepSeeding || v.excluded.held ? `left out: ${v.excluded.keepSeeding} kept seeding, ${v.excluded.held} on hold` : '',
  ].filter(Boolean).map((t) => ` · ${t}`).join('');
  const groupChecking = (g: Group) => (g.members ?? []).filter((m) => !m.verdict || m.verdict === 'checking').length;
  const removableTotal = $derived(groups.reduce((n, g) => n + g.removable, 0));

  let reviewing = $state<Group['key']>();
  const reviewed = $derived(groups.find((g) => g.key === reviewing));
  let reviewEl = $state<HTMLElement>();
  function review(g: Group) {
    reviewing = g.key;
    queueMicrotask(() => reviewEl?.scrollIntoView?.({ block: 'start' }));
  }

  // Confirm: the group, the count the owner sees, and a note when the group changed since it was shown.
  let confirming = $state<{ key: Group['key']; count: number; changed: boolean }>();
  let confirmOpen = $state(false);
  let busy = $state<Group['key']>();
  let groupError = $state<Partial<Record<Group['key'], string>>>({});
  let results = $state<{ key: Group['key']; rows: (CleanupOutcome & { label: string })[] }>();

  function askRemove(g: Group) {
    confirming = { key: g.key, count: g.removable, changed: false };
    confirmOpen = true;
  }
  async function remove() {
    if (!confirming || !client) return;
    const { key, count } = confirming;
    const names = new Map((groups.find((g) => g.key === key)?.members ?? []).map((m) => [m.torrentId, m.name]));
    busy = key;
    groupError[key] = undefined;
    try {
      const answer = await confirmCleanup(api, client.key, key, count);
      if (answer.changed) {
        await cleanup.load(true);
        if (!answer.removable) {
          toasts.push({ message: 'Nothing left to remove in this group', detail: 'The group changed while you looked; every torrent in it now stays.', tone: 'info' });
          return;
        }
        // The dialog closed on confirm: open it again with the new count.
        confirming = { key, count: answer.removable, changed: true };
        confirmOpen = true;
        return;
      }
      results = { key, rows: (answer.result.results ?? []).map((r) => ({ ...r, label: r.name || names.get(r.torrentId) || `Torrent ${r.torrentId}` })) };
      toasts.push(cleanupNotice(answer.result));
      void cleanup.load(true);
      void archive.reload();
    } catch (e) {
      groupError[key] = `${toApiError(e).message} Nothing was removed.`;
    } finally {
      busy = undefined;
    }
  }

  // ── repeats: downloads the library already holds as well or better (read only) ──
  const repeats = new Resource((s) => (client ? loadRepeats(api, client.key, s) : Promise.resolve(undefined)));
  $effect(() => {
    void client?.key;
    untrack(() => { if (client && tab === 'repeats') void repeats.load(); });
  });
  const repeatColumns: Column<RepeatEntry>[] = [
    { id: 'name', label: 'Torrent', value: (r) => r.name, phone: 'title' },
    { id: 'items', label: 'In the library', width: '14rem', value: (r) => r.items.join(', '), phone: 'meta', priority: 1 },
    { id: 'size', label: 'Size', width: '5.5rem', align: 'end', value: (r) => r.size, phone: 'meta' },
    { id: 'files', label: 'Files', width: '9rem', value: (r) => `${r.filesDeleted} deleted · ${r.filesKept} kept`, phone: 'meta', priority: 2 },
    { id: 'group', label: 'Outcome', width: '16rem', value: (r) => repeatGroupLabel(r.group), phone: 'trailing' },
  ];

  const memberColumns: Column<CleanupMember>[] = [
    { id: 'name', label: 'Torrent', value: (m) => m.name, phone: 'title' },
    { id: 'size', label: 'Size', width: '5.5rem', align: 'end', value: (m) => m.size, phone: 'meta' },
    { id: 'phase', label: 'In the client', width: '9.5rem', value: (m) => m.phase, phone: 'hidden', priority: 1 },
    { id: 'verdict', label: 'Library', width: '9.5rem', value: (m) => m.verdict, phone: 'hidden', priority: 2 },
    { id: 'files', label: 'Files', width: '9rem', value: (m) => `${m.delete} deleted · ${m.keep} kept`, phone: 'meta', priority: 1 },
    { id: 'outcome', label: 'On confirm', width: '13rem', value: (m) => (m.removable ? 'Removed' : m.why), phone: 'trailing' },
  ];
  const resultColumns: Column<CleanupOutcome & { label: string }>[] = [
    { id: 'name', label: 'Torrent', value: (r) => r.label, phone: 'title' },
    { id: 'outcome', label: 'Outcome', width: '11rem', value: (r) => r.outcome, phone: 'trailing' },
    { id: 'removed', label: 'Files deleted', width: '7rem', align: 'end', value: (r) => r.filesRemoved, phone: 'meta' },
    { id: 'kept', label: 'Files kept', width: '6.5rem', align: 'end', value: (r) => r.filesKept, phone: 'meta' },
    { id: 'why', label: 'Note', width: '14rem', value: (r) => r.why, phone: 'meta', priority: 1 },
  ];

  // ── archive ────────────────────────────────────────────────────────────────
  class Archive {
    rows = $state<TorrentRecord[]>([]);
    cursor = $state<string>();
    loadingMore = $state(false);
    filter = $state<ArchiveFilter>('all');
    first = new Resource(async (s) => {
      const p = await loadArchive(api, { filter: this.filter }, undefined, s);
      this.rows = p.items;
      this.cursor = p.nextCursor;
      return p;
    });
    reload = () => this.first.load(true);
    more = async () => {
      if (!this.cursor || this.loadingMore) return;
      this.loadingMore = true;
      try {
        const p = await loadArchive(api, { filter: this.filter }, this.cursor);
        this.rows = [...this.rows, ...p.items];
        this.cursor = p.nextCursor;
      } catch (e) {
        toasts.push({ message: "Couldn't load more torrents", detail: toApiError(e).message, tone: 'error' });
      } finally {
        this.loadingMore = false;
      }
    };
  }
  const archive = new Archive();

  async function readd(id: number, name: string) {
    try {
      toasts.push(redownloadNotice(name, await redownload(api, id)));
      void archive.reload();
    } catch (e) {
      const err = toApiError(e);
      const why = err.status === 409 ? 'The client already holds it.' : err.status === 422 ? 'lootarr has no magnet or .torrent file for it.' : err.message;
      toasts.push({ message: `${name} was not re-added`, detail: why, tone: 'error' });
    }
  }

  let forgetting = $state<TorrentRecord>();
  let forgetOpen = $state(false);
  let forgetBusy = $state(false);
  async function forget() {
    if (!forgetting) return;
    const r = forgetting;
    forgetBusy = true;
    try {
      await forgetTorrent(api, r.id);
      forgetOpen = false;
      archive.rows = archive.rows.filter((x) => x.id !== r.id);
      toasts.push({ message: `Forgot ${r.name}`, tone: 'ok' });
    } catch (e) {
      forgetOpen = false;
      toasts.push({ message: `${r.name} was not forgotten`, detail: toApiError(e).message, tone: 'error' });
    } finally {
      forgetBusy = false;
    }
  }

  // ── offers ─────────────────────────────────────────────────────────────────
  const offers = new Resource((s) => loadOffers(api, 'open', s));
  let answering = $state<number>();
  async function answer(o: TorrentOffer, accept: boolean) {
    answering = o.id;
    try {
      if (accept) toasts.push(redownloadNotice(o.name, await answerOffer(api, o.id, true)));
      else { await answerOffer(api, o.id, false); toasts.push({ message: `Dismissed the offer for ${o.name}`, tone: 'ok' }); }
      void offers.load(true);
    } catch (e) {
      toasts.push({ message: accept ? `${o.name} was not re-added` : 'The offer was not dismissed', detail: toApiError(e).message, tone: 'error' });
    } finally {
      answering = undefined;
    }
  }
  const offerColumns: Column<TorrentOffer>[] = [
    { id: 'name', label: 'Release', value: (o) => o.name, phone: 'title' },
    { id: 'path', label: 'Missing file', value: (o) => o.path, phone: 'meta', priority: 1 },
    { id: 'offered', label: 'Offered', width: '7rem', value: (o) => o.offeredAt, phone: 'meta' },
    { id: 'actions', label: 'Actions', width: '13rem', hideLabel: true, value: () => '', phone: 'trailing' },
  ];

  onMount(() => {
    void clients.load();
    void archive.first.load();
    void offers.load();
    const offs = [
      refetchOn(live, ['torrent.removed', 'download.removed'], () => { void cleanup.load(true); void archive.reload(); if (repeats.data) void repeats.load(true); }, 800),
      refetchOn(live, ['torrent.redownload_offered', 'grab.sent'], () => void offers.load(true), 800),
    ];
    return () => offs.forEach((off) => off());
  });

  const tabs = $derived([
    { id: 'cleanup', label: 'Cleanup', count: cleanup.data ? removableTotal : undefined },
    { id: 'repeats', label: 'Repeats', count: repeats.data?.totals.remove?.count },
    { id: 'archive', label: 'Archive' },
    { id: 'offers', label: 'Offers', count: offers.data?.length },
  ]);
  const description = $derived(covered.length ? `Magnets, cleanup and re-downloads for ${covered.map((c) => c.name || c.key).join(', ')}` : 'Magnets, cleanup and re-downloads for your download clients');
</script>

{#snippet memberCell(m: CleanupMember, c: Column<CleanupMember>)}
  {#if c.id === 'size'}<Quantity kind="bytes" value={m.size} />
  {:else if c.id === 'phase'}<StatusBadge family="torrentPhase" value={m.phase} size="sm" appearance="plain" />
  {:else if c.id === 'verdict'}<StatusBadge family="torrentVerdict" value={m.verdict || 'unchecked'} size="sm" appearance="plain" />
  {:else if c.id === 'outcome'}{#if m.removable}<StatusBadge family="download" value="removed" size="sm" appearance="plain" />{:else}<span class="muted">Stays: {m.why}</span>{/if}
  {:else}{c.value?.(m)}{/if}
{/snippet}

{#snippet resultCell(r: CleanupOutcome & { label: string }, c: Column<CleanupOutcome & { label: string }>)}
  {#if c.id === 'outcome'}<StatusBadge family="cleanupOutcome" value={r.outcome} size="sm" appearance="plain" />
  {:else if c.id === 'why'}<span class="muted">{r.why || '—'}</span>
  {:else}{c.value?.(r)}{/if}
{/snippet}

{#snippet offerCell(o: TorrentOffer, c: Column<TorrentOffer>)}
  {#if c.id === 'offered'}<Timestamp value={o.offeredAt} />
  {:else if c.id === 'path'}<span class="path" title={o.path}>{o.path}</span>
  {:else if c.id === 'actions'}
    <span class="acts">
      <Button size="sm" icon="download" loading={answering === o.id} disabled={answering !== undefined} onclick={() => answer(o, true)}>Re-download</Button>
      <Button size="sm" variant="ghost" disabled={answering !== undefined} onclick={() => answer(o, false)}>Dismiss</Button>
    </span>
  {:else}{c.value?.(o)}{/if}
{/snippet}

{#snippet cleanupTab()}
  {#if clients.loading && !clients.data}
    <Skeleton shape="block" height="12rem" />
  {:else if clients.error && !clients.data}
    <ErrorState title="Couldn't load the download clients" code={clients.error.label} onretry={clients.retry} level={2}>{clients.error.message}</ErrorState>
  {:else if !client}
    <EmptyState title="No download client can report its torrents" icon="plug" level={2}>
      The cleanup works with clients that list their torrents and files, such as qBittorrent. Add one under Settings › Plugins & integrations.
    </EmptyState>
  {:else}
    <div class="stack">
      <div class="bar">
        {#if covered.length > 1}
          <SegmentedControl label="Client" size="sm" bind:value={() => client.key, (v) => (clientKey = v)} options={covered.map((c) => ({ value: c.key, label: c.name || c.key }))} />
        {/if}
        {#if cleanup.data}
          <p class="meta">
            Checked <Timestamp value={cleanup.data.checkedAt} />{cleanupMeta(cleanup.data)}
          </p>
        {/if}
        <Button size="sm" icon="refresh" loading={checkingNow} onclick={checkNow}>Check files now</Button>
      </div>

      {#if cleanup.loading && !cleanup.data}
        <div class="groups" aria-busy="true">{#each Array(4) as _, i (i)}<Skeleton shape="block" height="11rem" />{/each}</div>
      {:else if cleanup.error && !cleanup.data}
        <ErrorState title="Couldn't load the cleanup of {clientName}" code={cleanup.error.label} onretry={cleanup.retry} level={2}>{cleanup.error.message}</ErrorState>
      {:else}
        <div class="groups">
          {#each groups as g (g.key)}
            {@const copy = cleanupGroupCopy(g.key)}
            <CleanupGroup title={copy.title} description={copy.description} count={g.count} size={g.size} removable={g.removable} removableSize={g.removableSize}
              kept={g.kept} checking={groupChecking(g)} busy={busy === g.key} error={groupError[g.key]} level={2}
              onreview={() => review(g)} onconfirm={() => askRemove(g)} />
          {/each}
        </div>
      {/if}

      {#if results}
        <section class="block" aria-labelledby="tr-results">
          <div class="row"><h2 id="tr-results">Results: {cleanupGroupCopy(results.key).title}</h2><Button size="sm" variant="ghost" icon="x" onclick={() => (results = undefined)}>Close</Button></div>
          <DataTable label="Cleanup results" rows={results.rows} columns={resultColumns} rowKey={(r) => String(r.torrentId)} cell={resultCell} noun="torrent" height="auto" />
        </section>
      {/if}

      {#if reviewed}
        <section class="block" aria-labelledby="tr-review" bind:this={reviewEl}>
          <div class="row"><h2 id="tr-review">{cleanupGroupCopy(reviewed.key).title}: {reviewed.count} {reviewed.count === 1 ? 'torrent' : 'torrents'}</h2><Button size="sm" variant="ghost" icon="x" onclick={() => (reviewing = undefined)}>Close</Button></div>
          <DataTable label="Torrents in {cleanupGroupCopy(reviewed.key).title}" rows={reviewed.members ?? []} columns={memberColumns} rowKey={(m) => String(m.torrentId)} cell={memberCell} noun="torrent" height="28rem">
            {#snippet empty()}<EmptyState title="This group is empty" icon="check" level={3}>Nothing in {clientName} falls in this group right now.</EmptyState>{/snippet}
          </DataTable>
        </section>
      {/if}
    </div>
  {/if}
{/snippet}

{#snippet repeatCell(r: RepeatEntry, c: Column<RepeatEntry>)}
  {#if c.id === 'size'}<Quantity kind="bytes" value={r.size} />
  {:else if c.id === 'group'}<span title={r.reason}>{repeatGroupLabel(r.group)}{#if r.group !== 'remove'}<span class="muted">: {r.reason}</span>{/if}</span>
  {:else}{c.value?.(r)}{/if}
{/snippet}

{#snippet repeatsTab()}
  {#if !client}
    <EmptyState title="No download client can report its torrents" icon="plug" level={2}>
      Repeat downloads are found in clients that list their torrents and files, such as qBittorrent.
    </EmptyState>
  {:else}
    <div class="stack">
      {#if repeats.data}<p class="meta">{repeatSummary(repeats.data, client.key)}</p>{/if}
      <DataTable label="Repeat downloads in {clientName}" rows={repeats.data?.torrents ?? []} columns={repeatColumns} rowKey={(r) => String(r.torrentId)}
        cell={repeatCell} noun="torrent" height="28rem" loading={repeats.loading && !repeats.data} error={repeats.error?.message}
        errorCode={repeats.error?.label} onretry={repeats.retry}>
        {#snippet empty()}
          <EmptyState title="No repeat downloads" icon="check" level={2}>No finished torrent in {clientName} repeats an episode, album or movie the library already has.</EmptyState>
        {/snippet}
      </DataTable>
    </div>
  {/if}
{/snippet}

{#snippet offersTab()}
  <DataTable label="Re-download offers" rows={offers.data ?? []} columns={offerColumns} rowKey={(o) => String(o.id)} cell={offerCell} noun="offer" height="auto"
    loading={offers.loading && !offers.data} error={offers.error?.message} errorCode={offers.error?.label} onretry={offers.retry}>
    {#snippet empty()}
      <EmptyState title="No offers" icon="check" level={2}>When a library file goes missing, lootarr offers to re-download the release it came from, here and in your notifications.</EmptyState>
    {/snippet}
  </DataTable>
{/snippet}

<ListPage title="Torrents" {description}>
  {#snippet banner()}{#if unsupported}<Banner tone="info" icon="plug">{unsupported}</Banner>{/if}{/snippet}
  {#snippet body()}
    <Tabs label="Torrents" {tabs} bind:value={tab} onchange={ontab}>
      {#snippet children(id)}
        {#if id === 'cleanup'}{@render cleanupTab()}
        {:else if id === 'repeats'}{@render repeatsTab()}
        {:else if id === 'archive'}
          <TorrentArchiveTable rows={archive.rows.map(archiveRow)} bind:filter={archive.filter} onfilterchange={() => void archive.first.load()}
            loadmagnet={(r) => loadMagnet(api, r.id)} onredownload={(r) => readd(r.id, r.name)}
            onforget={(r) => { forgetting = archive.rows.find((x) => x.id === r.id); forgetOpen = !!forgetting; }}
            loading={archive.first.loading && !archive.rows.length} error={archive.first.error?.message} errorCode={archive.first.error?.label} onretry={archive.first.retry}
            hasMore={!!archive.cursor} loadingMore={archive.loadingMore} onloadmore={archive.more} />
        {:else}{@render offersTab()}{/if}
      {/snippet}
    </Tabs>
  {/snippet}
</ListPage>

{#if confirming}
  <ConfirmDialog bind:open={confirmOpen} title="Remove {confirming.count} {confirming.count === 1 ? 'torrent' : 'torrents'} from {clientName}?"
    consequences={cleanupConsequences(confirming.count, clientName)} confirmLabel="Remove {confirming.count}" loading={busy === confirming.key}
    undoable="Every removed torrent keeps its magnet: re-download any of them from the Archive."
    onconfirm={remove} oncancel={() => (confirmOpen = false)}>
    {#if confirming.changed}
      <p class="changed" role="status">The group changed while you looked: {confirming.count} {confirming.count === 1 ? 'torrent is' : 'torrents are'} removable now. Confirm again to remove {confirming.count === 1 ? 'it' : 'them'}.</p>
    {/if}
  </ConfirmDialog>
{/if}

{#if forgetting}
  <ConfirmDialog bind:open={forgetOpen} title="Forget {forgetting.name}?" loading={forgetBusy}
    consequences={['Deletes its archived magnet and .torrent file', 'Closes its re-download offers']} undoable={false} confirmLabel="Forget"
    onconfirm={forget} oncancel={() => (forgetOpen = false)} />
{/if}

<style>
  .stack { display: grid; gap: var(--space-4); min-width: 0; }
  .bar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-4); }
  .meta { flex: 1; min-width: 12rem; font-size: var(--text-sm); color: var(--ink-muted); }
  .groups { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 22rem), 1fr)); gap: var(--space-4); }
  .block { display: grid; gap: var(--space-3); min-width: 0; }
  .row { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); flex-wrap: wrap; }
  h2 { font-size: var(--text-lg); }
  .muted { color: var(--ink-muted); }
  .path { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-family: var(--font-mono); font-size: var(--text-sm); }
  .acts { display: flex; gap: var(--space-1-5); justify-content: flex-end; }
  .changed { font-size: var(--text-md); color: var(--tone-warn-ink); }
</style>
