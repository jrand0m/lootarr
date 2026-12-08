// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// System › Federation: the words and numbers the page shows for peers, transfers, offers and
// recent changes. Pure: callers pass `now`.
import { formatRelative } from '../lib/format/time';
import { formatSpeed } from '../lib/format/quantity';
import type { TimelineEntry } from '../lib/components/organisms/Timeline/Timeline.svelte';
import type { FederationFallback,
  FederationChange, FederationNode, FederationOffer, FederationPeer, FederationStatus, FederationTransfer, HealthStatus,
} from './api/types';
import { healthRank } from './model';

const plural = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`;
const sentence = (s: string) => {
  const t = s.replace(/[_-]+/g, ' ');
  return `${t.charAt(0).toUpperCase()}${t.slice(1)}`;
};

/** The health a peer shows: forgotten peers are off, paused ones need an owner decision, otherwise the server's reading. */
export function peerHealth(p: FederationPeer): HealthStatus {
  if (p.forgotten) return 'disabled';
  return p.paused ? 'action_needed' : p.health;
}

export const peerRank = (p: FederationPeer) => healthRank[peerHealth(p)];

/** Problems first, then healthy peers, then forgotten ones; each group by name. */
export const sortPeers = (peers: FederationPeer[]) => peers.slice().sort((a, b) => peerRank(a) - peerRank(b) || a.name.localeCompare(b.name));

export const lagText = (p: FederationPeer) => (p.lag ? `${plural(p.lag, 'change')} behind` : 'In step');

export const lastSyncText = (p: FederationPeer, now: Date) => (p.lastSyncAt ? `Synced ${formatRelative(new Date(p.lastSyncAt), now)}` : 'Not synced yet');

export const pendingText = (n: number) => (n ? `${plural(n, 'change')} waiting` : 'Nothing waiting');

const pauseText: Record<string, (p: FederationPeer, node: FederationNode) => string> = {
  mode_mismatch: (p, node) => `Paused: ${p.name} runs in ${p.mode} mode and this node in ${node.mode} mode`,
  version: (p, node) => `Paused: ${p.name} speaks protocol ${p.protocol} and this node protocol ${node.protocol}`,
  identity: () => 'Paused: the address now answers as a different node',
};

/** One plain line on where a peer stands. */
export function peerStatusText(p: FederationPeer, node: FederationNode): string {
  if (p.forgotten) return 'Forgotten until it says hello again';
  if (p.paused) return pauseText[p.paused]?.(p, node) ?? 'Paused';
  if (p.status === 'backing_off') return 'Out of reach; lootarr tries again with growing pauses';
  if (p.status === 'syncing') return 'Syncing now';
  return p.lag ? lagText(p) : 'Up to date';
}

const modeLine = (p: FederationPeer) => `${p.name} (${p.mode})`;
const joinNames = (xs: string[]) => `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`;

/** The page banner when peers wait on a mode match; none when every peer shares this node's mode. */
export function mismatchBanner(s: FederationStatus): string | undefined {
  const off = s.peers.filter((p) => p.paused === 'mode_mismatch' && !p.forgotten);
  if (!off.length) return undefined;
  if (off.length === 1) return `${off[0].name} runs in ${off[0].mode} mode and this node in ${s.node.mode} mode. Sharing with it resumes once both use the same mode.`;
  return `${joinNames(off.map(modeLine))} run a different mode than this node (${s.node.mode}). Sharing with them resumes once the modes match.`;
}

export const transferProgress = (t: FederationTransfer) => (t.size > 0 ? Math.min(1, t.done / t.size) : 0);

const transferNotes: Partial<Record<FederationTransfer['state'], string>> = {
  stalled: 'Waiting for the peer to come back', queued: 'Waiting to start', completed: 'Handed to the import',
};
export function transferRateText(t: FederationTransfer): string {
  if (t.state === 'downloading') return formatSpeed(t.rate);
  if (t.state === 'failed') return t.error || 'The transfer stopped';
  return transferNotes[t.state] ?? '';
}

/** A peer's name for an id the API names it by; the id itself when the peer is unknown or has no name. */
export const peerLabel = (peers: FederationPeer[], ref: string) => peers.find((p) => p.id === ref)?.name || ref;

export const offerLabel = (o: FederationOffer, peerName = o.peer) => `Get from ${peerName}`;
export const offerTitle = (o: FederationOffer) => (o.unit ? `${o.title} · ${o.unit}` : o.title);

export function offerReasonText(o: FederationOffer): string {
  const has = o.quality ? `the peer has ${o.quality}` : 'the peer has it';
  if (o.reason === 'stalled') return `Your download stalled and ${has}`;
  if (o.reason === 'not-found') return `Search found nothing and ${has}`;
  return sentence(o.reason);
}

const searches = (n: number) => (n === 1 ? '1 search' : `${n} searches`);

function notFoundText(f: FederationFallback): string {
  if (f.notFound === 'off') return 'off';
  const how = f.notFound === 'manual' ? 'offered' : f.notFound;
  return `${how} after ${searches(f.afterMisses)}`;
}

/** When this node takes files from the peer, in one line. */
export function fallbackText(f: FederationFallback): string {
  const parts = [`Stalled downloads: ${f.stalled}`, `Nothing found: ${notFoundText(f)}`];
  if (f.window) parts.push(f.window);
  return parts.join(' · ');
}

const opWords: Record<string, string> = { add: 'Added', remove: 'Removed', edit: 'Changed', update: 'Changed' };

export function changeEntry(c: FederationChange): TimelineEntry {
  return {
    id: `${c.origin}:${c.itemKey}:${c.at}:${c.op}`,
    at: c.at,
    kind: 'apply',
    title: `${opWords[c.op] ?? sentence(c.op)} ${c.title}`,
    actor: c.originName,
    detail: c.applied ? undefined : 'Waiting to be applied here',
    fields: [{ label: 'Kind', value: c.kind }],
  };
}
