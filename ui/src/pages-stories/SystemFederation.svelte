<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): System › Federation in each state the page can be in. -->
<script lang="ts" module>
  import type { FederationChange, FederationExperiment, FederationOffer, FederationPeer, FederationStatus, FederationTransfer } from '../app/api/types';
  import { NOW } from '../lib/storybook/fixtures';

  export type Scenario = 'healthy' | 'degraded' | 'mismatch' | 'transfers' | 'offers' | 'backfill' | 'empty' | 'off';

  const ago = (min: number) => new Date(NOW - min * 60_000).toISOString();
  const node = { id: 'home', name: 'Home', mode: 'active', protocol: '1' };
  const peer = (o: Partial<FederationPeer>): FederationPeer => ({
    id: 'cabin', name: 'Cabin', url: 'https://cabin.example.net', kinds: ['movie', 'tv'], status: 'idle', health: 'ok', lastSyncAt: ago(4), lag: 0,
    mode: 'active', protocol: '1', paused: '', forgotten: false, fallback: { stalled: 'automatic', notFound: 'manual', afterMisses: 3, downloadLimit: 0, window: '' }, ...o,
  });
  const cabin = peer({});
  const barn = peer({ id: 'barn', name: 'Barn', url: 'https://barn.example.net', kinds: ['music'], lastSyncAt: ago(11), lag: 3 });
  const status = (peers: FederationPeer[], enabled = true, pending = 0): FederationStatus => ({ enabled, node, peers, pending, compactionHeldBy: [] });

  export const statuses: Record<Scenario, FederationStatus> = {
    healthy: status([cabin, barn], true, 3),
    degraded: { ...status([cabin, peer({ id: 'barn', name: 'Barn', kinds: ['music'], status: 'backing_off', health: 'failing', lastSyncAt: ago(60 * 7), lag: 41 })], true, 41), compactionHeldBy: ['Barn'] },
    mismatch: status([cabin, peer({ id: 'barn', name: 'Barn', kinds: ['music'], mode: 'shadow', paused: 'mode_mismatch', status: 'paused', lastSyncAt: ago(60 * 30) })]),
    transfers: status([cabin, barn]),
    offers: status([cabin, barn]),
    backfill: status([cabin, barn]),
    empty: status([]),
    off: status([], false),
  };
  export const transferRows: FederationTransfer[] = [
    { downloadId: 1, itemKey: 'movie:603', title: 'The Matrix', peer: 'Cabin', state: 'downloading', size: 8.4e9, done: 3.1e9, rate: 11.5e6 },
    { downloadId: 2, itemKey: 'tv:95396:s02e03', title: 'Severance · S02E03', peer: 'Cabin', state: 'stalled', size: 2.2e9, done: 0.4e9, rate: 0 },
    { downloadId: 3, itemKey: 'movie:11', title: 'Star Wars', peer: 'Barn', state: 'queued', size: 6.1e9, done: 0, rate: 0 },
    { downloadId: 4, itemKey: 'movie:78', title: 'Blade Runner', peer: 'Cabin', state: 'failed', size: 5e9, done: 1e9, rate: 0, error: 'The file changed on the peer' },
  ];
  export const offerRows: FederationOffer[] = [
    { itemKey: 'movie:603', unit: '', title: 'The Matrix', peer: 'Cabin', reason: 'stalled', createdAt: ago(25) },
    { itemKey: 'tv:95396', unit: 'S02E04', title: 'Severance', peer: 'Cabin', reason: 'not-found', quality: 'Bluray-1080p', createdAt: ago(90) },
  ];
  export const experimentRows: FederationExperiment[] = [
    { peer: 'barn', kind: 'music', startedAt: ago(180), itemsTotal: 412, itemsDone: 167, itemsRemaining: 245, itemsMissing: 31, itemsFailed: 0,
      bytesTotal: 38e9, bytesDone: 15.2e9, bytesRemaining: 22.8e9, estimated: true, rate: 1.41e6, hourRate: 1.9e6, eta: ago(-270) },
    { peer: 'cabin', kind: 'movie', startedAt: ago(60 * 26), itemsTotal: 18, itemsDone: 18, itemsRemaining: 0, itemsMissing: 2, itemsFailed: 1,
      bytesTotal: 141e9, bytesDone: 141e9, bytesRemaining: 0, estimated: false, rate: 1.6e6, hourRate: 0, finishedAt: ago(95) },
    { peer: 'cabin', kind: 'tv', startedAt: ago(2), itemsTotal: 0, itemsDone: 0, itemsRemaining: 0, itemsMissing: 0, itemsFailed: 0,
      bytesTotal: 0, bytesDone: 0, bytesRemaining: 0, estimated: false, rate: 0, hourRate: 0 },
  ];
  export const changeRows: FederationChange[] = [
    { at: ago(4), origin: 'cabin', originName: 'Cabin', kind: 'movie', itemKey: 'movie:603', title: 'The Matrix', op: 'add', applied: true },
    { at: ago(12), origin: 'barn', originName: 'Barn', kind: 'music', itemKey: 'music:7', title: 'Kind of Blue', op: 'edit', applied: true },
    { at: ago(40), origin: 'cabin', originName: 'Cabin', kind: 'tv', itemKey: 'tv:95396', title: 'Severance', op: 'remove', applied: false },
  ];
</script>

<script lang="ts">
  import Shell from './Shell.svelte';
  import FederationView from '../app/screens/system/FederationView.svelte';
  import { nowDate } from '../lib/storybook/fixtures';

  let { scenario = 'healthy' }: { scenario?: Scenario } = $props();
  const busy = $derived(scenario !== 'off' && scenario !== 'empty');
</script>

<Shell path="/system/federation">
  <FederationView status={statuses[scenario]} now={nowDate}
    transfers={busy && (scenario === 'transfers' || scenario === 'healthy') ? transferRows : []}
    offers={scenario === 'offers' || scenario === 'healthy' ? offerRows : []}
    changes={busy ? changeRows : []}
    experiments={scenario === 'backfill' || scenario === 'healthy' ? experimentRows : []} />
</Shell>
