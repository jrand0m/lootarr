<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- System › Federation: peers, backfill, transfers, offers and recent changes; live via health.changed. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { toApiError } from '../../api/client';
  import type { FederationChanges, FederationExperiment, FederationOffer, FederationPeer, FederationStatus, FederationTransfer } from '../../api/types';
  import FederationView from './FederationView.svelte';

  const { api, live, toasts } = app();
  const status = new Resource((s) => api.get<FederationStatus>('federation', undefined, s));
  const transfers = new Resource((s) => api.list<FederationTransfer>('federation/transfers', undefined, s));
  const offers = new Resource((s) => api.list<FederationOffer>('federation/offers', undefined, s));
  const changes = new Resource((s) => api.get<FederationChanges>('federation/changes', { limit: 20 }, s));
  const experiments = new Resource((s) => api.list<FederationExperiment>('federation/experiments', undefined, s));
  const all = [status, transfers, offers, changes, experiments];
  const reload = (quiet: boolean) => all.forEach((r) => void r.load(quiet));
  onMount(() => {
    reload(false);
    return refetchOn(live, ['health.changed', 'federation.applied'], () => reload(true), 300);
  });

  let syncing = $state<string | undefined>();
  let accepting = $state<string | undefined>();
  let restarting = $state<string | undefined>();

  /** Runs one action: toast the outcome, then refresh what it changed. */
  async function act(run: () => Promise<unknown>, ok: { message: string; detail?: string }, failed: string) {
    try {
      await run();
      toasts.push({ ...ok, tone: 'ok' });
      reload(true);
    } catch (e) {
      toasts.push({ message: failed, detail: toApiError(e).message, tone: 'error' });
    }
  }

  async function sync(peer?: string) {
    syncing = peer ?? 'all';
    await act(() => api.post('federation/sync', peer ? { peer } : {}), { message: 'Sync started', detail: 'Peers are asked for their latest changes now.' }, 'The sync did not start');
    syncing = undefined;
  }
  const forget = (p: FederationPeer) =>
    act(() => api.post(`federation/peers/${encodeURIComponent(p.id)}/forget`), { message: `${p.name} forgotten`, detail: 'It shows up again when it says hello.' }, `${p.name} was not forgotten`);
  async function accept(o: FederationOffer) {
    accepting = `${o.itemKey}|${o.unit}|${o.peer}`;
    await act(() => api.post('federation/offers/accept', { itemKey: o.itemKey, unit: o.unit, peer: o.peer }), { message: `Getting ${o.title}`, detail: 'The transfer shows up under Transfers.' }, `${o.title} was not started`);
    accepting = undefined;
  }
  async function restart(e: FederationExperiment) {
    restarting = `${e.peer}|${e.kind}`;
    await act(() => api.post('federation/experiments', { peer: e.peer, kind: e.kind }), { message: `Backfill of ${e.kind} restarted`, detail: 'The clock starts now and the missing items are listed again.' }, 'The backfill did not restart');
    restarting = undefined;
  }
</script>

<FederationView status={status.data} transfers={transfers.data} offers={offers.data} changes={changes.data?.items} experiments={experiments.data}
  loading={status.loading && !status.data} error={status.error?.message} errorCode={status.error?.label} onretry={status.retry}
  {syncing} {accepting} {restarting} onrestart={restart} onsync={sync} onforget={forget} onaccept={accept} />
