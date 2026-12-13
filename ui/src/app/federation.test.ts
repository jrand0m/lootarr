// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import {
  changeEntry, lagText, peerLabel, lastSyncText, mismatchBanner, offerLabel, offerReasonText, fallbackText, offerTitle, pendingText, peerRank, peerStatusText, peerHealth,
  sortPeers, transferProgress, transferRateText, experimentProgress, experimentItemsText, experimentBytesText, experimentSpeedText, experimentEndText,
} from './federation';
import type { FederationExperiment, FederationChange, FederationOffer, FederationPeer, FederationStatus, FederationTransfer } from './api/types';

const NOW = new Date('2026-12-02T12:00:00Z');
const node = { id: 'home', name: 'Home', mode: 'active', protocol: '1' };
const peer = (o: Partial<FederationPeer> = {}): FederationPeer => ({
  id: 'cabin', name: 'Cabin', url: 'https://cabin.example', kinds: ['movie'], status: 'idle', health: 'ok', lag: 0, mode: 'active', protocol: '1',
  paused: '', forgotten: false, fallback: { stalled: 'automatic', notFound: 'manual', afterMisses: 3, downloadLimit: 0, window: '' }, ...o,
});
const transfer = (o: Partial<FederationTransfer> = {}): FederationTransfer => ({
  downloadId: 1, itemKey: 'movie:603', title: 'The Matrix', peer: 'Cabin', state: 'downloading', size: 1000, done: 250, rate: 2_000_000, ...o,
});
const offer = (o: Partial<FederationOffer> = {}): FederationOffer => ({
  itemKey: 'movie:603', unit: '', title: 'The Matrix', peer: 'Cabin', reason: 'stalled', createdAt: '2026-12-02T11:00:00Z', ...o,
});

describe('peerHealth and rank', () => {
  it('shows the health the server reports for a syncing peer', () => {
    expect(peerHealth(peer({ health: 'failing' }))).toBe('failing');
    expect(peerHealth(peer())).toBe('ok');
  });
  it('treats a paused peer as needing action and a forgotten one as disabled', () => {
    expect(peerHealth(peer({ paused: 'mode_mismatch' }))).toBe('action_needed');
    expect(peerHealth(peer({ forgotten: true, paused: 'identity' }))).toBe('disabled');
  });
  it('lists problems first, then healthy peers, then forgotten ones, each by name', () => {
    const peers = [peer({ id: 'b', name: 'Barn' }), peer({ id: 'f', name: 'Far', forgotten: true }), peer({ id: 'a', name: 'Attic', health: 'failing' }), peer({ id: 'c', name: 'Cabin' })];
    expect(sortPeers(peers).map((p) => p.id)).toEqual(['a', 'b', 'c', 'f']);
    expect(peerRank(peer({ paused: 'version' }))).toBeLessThan(peerRank(peer()));
  });
  it('orders peers of the same standing by name whatever order they arrive in', () => {
    expect(sortPeers([peer({ id: 'c', name: 'Cabin' }), peer({ id: 'b', name: 'Barn' })]).map((p) => p.id)).toEqual(['b', 'c']);
  });
});

describe('peerStatusText', () => {
  it.each([
    [{}, 'Up to date'],
    [{ lag: 3 }, '3 changes behind'],
    [{ status: 'syncing' as const }, 'Syncing now'],
    [{ status: 'backing_off' as const, health: 'failing' as const }, 'Out of reach; lootarr tries again with growing pauses'],
    [{ forgotten: true, status: 'forgotten' as const }, 'Forgotten until it says hello again'],
    [{ paused: 'identity' as const }, 'Paused: the address now answers as a different node'],
  ])('%j reads "%s"', (o, text) => expect(peerStatusText(peer(o), node)).toBe(text));
  it('names both modes when they differ', () => {
    expect(peerStatusText(peer({ paused: 'mode_mismatch', mode: 'shadow' }), node)).toBe('Paused: Cabin runs in shadow mode and this node in active mode');
  });
  it('keeps an unknown pause reason readable', () => {
    expect(peerStatusText(peer({ paused: 'something_new' as FederationPeer['paused'] }), node)).toBe('Paused');
  });
  it('names both protocol versions on a version mismatch', () => {
    expect(peerStatusText(peer({ paused: 'version', protocol: '2' }), node)).toBe('Paused: Cabin speaks protocol 2 and this node protocol 1');
  });
});

describe('lag and last sync', () => {
  it('counts changes behind', () => {
    expect(lagText(peer())).toBe('In step');
    expect(lagText(peer({ lag: 1 }))).toBe('1 change behind');
    expect(lagText(peer({ lag: 12 }))).toBe('12 changes behind');
  });
  it('says when the last sync was, or that none happened', () => {
    expect(lastSyncText(peer(), NOW)).toBe('Not synced yet');
    expect(lastSyncText(peer({ lastSyncAt: '2026-12-02T11:55:00Z' }), NOW)).toBe('Synced 5m ago');
  });
  it('words what is waiting', () => {
    expect(pendingText(0)).toBe('Nothing waiting');
    expect(pendingText(1)).toBe('1 change waiting');
    expect(pendingText(4)).toBe('4 changes waiting');
  });
});

describe('transfers', () => {
  it('measures progress as a fraction and guards an unknown size', () => {
    expect(transferProgress(transfer())).toBe(0.25);
    expect(transferProgress(transfer({ size: 0, done: 0 }))).toBe(0);
    expect(transferProgress(transfer({ state: 'completed', done: 1000 }))).toBe(1);
    expect(transferProgress(transfer({ size: 1, done: 1 }))).toBe(1);
  });
  it('words the rate by state', () => {
    expect(transferRateText(transfer())).toBe('2.0 MB/s');
    expect(transferRateText(transfer({ state: 'stalled', rate: 0 }))).toBe('Waiting for the peer to come back');
    expect(transferRateText(transfer({ state: 'queued', rate: 0 }))).toBe('Waiting to start');
    expect(transferRateText(transfer({ state: 'failed', error: 'checksum mismatch' }))).toBe('checksum mismatch');
    expect(transferRateText(transfer({ state: 'failed' }))).toBe('The transfer stopped');
    expect(transferRateText(transfer({ state: 'completed', rate: 0 }))).toBe('Handed to the import');
  });
});

describe('offers', () => {
  it('labels the action with the peer', () => {
    expect(offerLabel(offer({ peer: 'Barn' }))).toBe('Get from Barn');
    expect(offerLabel(offer({ peer: 'barn' }), 'The Barn')).toBe('Get from The Barn');
  });
  it('shows a peer by its name and falls back to the reference', () => {
    expect(peerLabel([peer({ id: 'cabin', name: 'Cabin' })], 'cabin')).toBe('Cabin');
    expect(peerLabel([], 'gone')).toBe('gone');
    expect(peerLabel([peer({ id: 'cabin', name: '' })], 'cabin')).toBe('cabin');
  });
  it('titles an offer with its unit when it has one', () => {
    expect(offerTitle(offer())).toBe('The Matrix');
    expect(offerTitle(offer({ title: 'Severance', unit: 'S02E03' }))).toBe('Severance · S02E03');
  });
  it('explains the reason in plain words and keeps an unknown reason readable', () => {
    expect(offerReasonText(offer({ reason: 'stalled' }))).toBe('Your download stalled and the peer has it');
    expect(offerReasonText(offer({ reason: 'not-found', quality: 'Bluray-1080p' }))).toBe('Search found nothing and the peer has Bluray-1080p');
    expect(offerReasonText(offer({ reason: 'not-found' }))).toBe('Search found nothing and the peer has it');
    expect(offerReasonText(offer({ reason: 'search_paced' }))).toBe('Search paced');
  });
  it('describes when files come from the peer', () => {
    const f = { stalled: 'automatic', notFound: 'manual', afterMisses: 3, downloadLimit: 0, window: '' };
    expect(fallbackText(f)).toBe('Stalled downloads: automatic · Nothing found: offered after 3 searches');
    expect(fallbackText({ ...f, stalled: 'off', notFound: 'off' })).toBe('Stalled downloads: off · Nothing found: off');
    expect(fallbackText({ ...f, notFound: 'automatic', afterMisses: 1, window: '01:00-06:00' })).toBe('Stalled downloads: automatic · Nothing found: automatic after 1 search · 01:00-06:00');
  });
});

describe('mismatchBanner', () => {
  const status = (peers: FederationPeer[]): FederationStatus => ({ enabled: true, node, peers, pending: 0, compactionHeldBy: [] });
  it('is absent while every peer shares the mode', () => expect(mismatchBanner(status([peer()]))).toBeUndefined());
  it('names the peer and both modes', () => {
    expect(mismatchBanner(status([peer({ paused: 'mode_mismatch', mode: 'shadow' })])))
      .toBe('Cabin runs in shadow mode and this node in active mode. Sharing with it resumes once both use the same mode.');
  });
  it('lists several peers', () => {
    const text = mismatchBanner(status([peer({ paused: 'mode_mismatch', mode: 'shadow' }), peer({ id: 'b', name: 'Barn', paused: 'mode_mismatch', mode: 'disabled' })]));
    expect(text).toBe('Cabin (shadow) and Barn (disabled) run a different mode than this node (active). Sharing with them resumes once the modes match.');
  });
});

describe('mismatchBanner with many peers', () => {
  it('lists three peers with commas and a final and', () => {
    const mk = (id: string, name: string, mode: string) => peer({ id, name, paused: 'mode_mismatch', mode });
    const text = mismatchBanner({ enabled: true, node, peers: [mk('a', 'Attic', 'shadow'), mk('b', 'Barn', 'disabled'), mk('c', 'Cabin', 'shadow')], pending: 0, compactionHeldBy: [] });
    expect(text).toBe('Attic (shadow), Barn (disabled) and Cabin (shadow) run a different mode than this node (active). Sharing with them resumes once the modes match.');
  });
});

describe('changeEntry', () => {
  const change = (o: Partial<FederationChange> = {}): FederationChange => ({
    at: '2026-12-02T11:00:00Z', origin: 'cabin', originName: 'Cabin', kind: 'movie', itemKey: 'movie:603', title: 'The Matrix', op: 'add', applied: true, ...o,
  });
  it('shows what happened, who sent it and the kind', () => {
    expect(changeEntry(change())).toMatchObject({
      kind: 'apply', title: 'Added The Matrix', actor: 'Cabin', at: '2026-12-02T11:00:00Z', fields: [{ label: 'Kind', value: 'movie' }],
    });
  });
  it('words removals and edits and marks an unapplied change', () => {
    expect(changeEntry(change({ op: 'remove' })).title).toBe('Removed The Matrix');
    expect(changeEntry(change({ op: 'edit' })).title).toBe('Changed The Matrix');
    expect(changeEntry(change({ applied: false })).detail).toBe('Waiting to be applied here');
  });
  it('gives each change its own id', () => {
    expect(changeEntry(change()).id).not.toBe(changeEntry(change({ itemKey: 'movie:604' })).id);
  });
});

describe('backfill experiments', () => {
  const exp = (o: Partial<FederationExperiment> = {}): FederationExperiment => ({
    peer: 'cabin', kind: 'music', startedAt: '2026-12-02T10:00:00Z', itemsTotal: 10, itemsDone: 4, itemsRemaining: 6, itemsMissing: 0, itemsFailed: 0,
    bytesTotal: 2e9, bytesDone: 5e8, bytesRemaining: 1.5e9, estimated: false, rate: 1.5e6, hourRate: 2e6, ...o,
  });
  it('measures progress by bytes, by items before any size is known, and not at all when empty', () => {
    expect(experimentProgress(exp())).toBe(0.25);
    expect(experimentProgress(exp({ bytesTotal: 0 }))).toBe(0.4);
    expect(experimentProgress(exp({ bytesTotal: 0, itemsTotal: 0 }))).toBe(0);
    expect(experimentProgress(exp({ bytesDone: 3e9 }))).toBe(1);
  });
  it('counts a single byte or a single item as a known total', () => {
    expect(experimentProgress(exp({ bytesTotal: 1, bytesDone: 1, itemsTotal: 0 }))).toBe(1);
    expect(experimentProgress(exp({ bytesTotal: 0, itemsTotal: 1, itemsDone: 1 }))).toBe(1);
  });
  it('names the items, the ones the peer lacks and the failed ones', () => {
    expect(experimentItemsText(exp())).toBe('4 of 10 items');
    expect(experimentItemsText(exp({ itemsTotal: 1, itemsDone: 1, itemsMissing: 2, itemsFailed: 1 }))).toBe('1 of 1 item · 2 not on the peer · 1 failed');
  });
  it('marks an estimated total', () => {
    expect(experimentBytesText(exp())).toBe('500 MB of 2.0 GB');
    expect(experimentBytesText(exp({ estimated: true }))).toBe('500 MB of about 2.0 GB');
  });
  it('shows both rates', () => {
    expect(experimentSpeedText(exp())).toBe('1.5 MB/s overall · 2.0 MB/s last hour');
  });
  it('says how it ends', () => {
    expect(experimentEndText(exp({ finishedAt: '2026-12-02T11:30:00Z' }), NOW)).toBe('Finished 30m ago, took 1h 30m');
    expect(experimentEndText(exp({ itemsTotal: 0 }), NOW)).toBe('Nothing to fetch');
    expect(experimentEndText(exp({ eta: '2026-12-03T09:00:00Z' }), NOW)).toMatch(/^Done around tomorrow \d\d:00$/);
    expect(experimentEndText(exp(), NOW)).toBe('Measuring');
  });
  it('lists the backfill policy of a peer when it has one', () => {
    expect(fallbackText({ stalled: 'automatic', notFound: 'off', held: 'automatic', afterMisses: 3, downloadLimit: 0, window: '' }))
      .toBe('Stalled downloads: automatic · Nothing found: off · Items it already has: automatic');
  });
});
