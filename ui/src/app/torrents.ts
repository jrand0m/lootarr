// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Torrents: the archive of every torrent lootarr has seen (with its magnet), the cleanup that clears a
// client group by group, and the re-download offers for library files that went missing. The calls of
// every torrents route plus the words the screens show; the words are pure.
import { ApiError, type Client, type Page, type Query } from './api/client';
import type {
  CleanupGroupKey, Download, RepeatGroup, RepeatReport, QueueTorrent, TorrentRemoval, CleanupResult, CleanupView, DownloaderLifecycle, DownloaderView, LiveEvent, Readd, TorrentDetail, TorrentOffer, TorrentRecord,
} from './api/types';
import type { Property } from '../lib/components/molecules/PropertyList/PropertyList.svelte';
import { removalText } from '../lib/components/molecules/RemovalNote/RemovalNote.svelte';
import { formatCount, formatDuration } from '../lib/format/quantity';
import { eventDetail } from './model';

const plural = (n: number, one: string) => `${formatCount(n)} ${one}${n === 1 ? '' : 's'}`;
const joinNames = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`);

// ── archive ──────────────────────────────────────────────────────────────────

/** The archive's filter chips. */
export type ArchiveFilter = 'all' | 'in-client' | 'grabbed' | 'not-grabbed' | 'removed';
export interface ArchiveQuery { filter: ArchiveFilter; q?: string; client?: string }

const filterQuery: Record<ArchiveFilter, Query> = {
  all: {}, 'in-client': { inClient: true }, grabbed: { grabbed: true }, 'not-grabbed': { grabbed: false }, removed: { inClient: false },
};

export const archiveQuery = (a: ArchiveQuery): Query => ({ client: a.client, ...filterQuery[a.filter], q: a.q });

export const loadArchive = (api: Client, a: ArchiveQuery, cursor?: string, signal?: AbortSignal): Promise<Page<TorrentRecord>> =>
  api.page<TorrentRecord>('torrents', cursor, 50, archiveQuery(a), signal);

export const loadTorrent = (api: Client, id: number, signal?: AbortSignal) => api.get<TorrentDetail>(`torrents/${id}`, undefined, signal);

/** The stored magnet of a torrent; '' when none is stored. */
export const loadMagnet = async (api: Client, id: number): Promise<string> => (await loadTorrent(api, id)).magnet || '';

/** Where the browser downloads the stored .torrent file. */
export const metadataUrl = (api: Client, id: number) => api.url(`torrents/${id}/metadata`);

export const forgetTorrent = (api: Client, id: number) => api.del(`torrents/${id}`);

export const redownload = (api: Client, id: number) => api.post<Readd>(`torrents/${id}/redownload`);

/** Why Forget is off for a record; undefined when it may go. */
export const forgetBlocked = (r: TorrentRecord) => (r.inClient ? 'The client still lists it; it can be forgotten once it leaves the client.' : undefined);

/** Why Re-download is off for a record; undefined when it can be re-added. */
export const redownloadBlocked = (r: TorrentRecord) => (r.inClient ? 'The client already holds it.' : undefined);

export interface Notice { message: string; detail?: string; tone: 'ok' | 'info' | 'warn'; actionLabel?: string; onaction?: () => void }

/** The toast after a re-download: the release and the download it started, with a way to the queue. */
export const redownloadNotice = (name: string, r: Readd): Notice => ({
  message: `Re-downloading ${name}`, detail: `Download ${r.downloadId} is in the queue.`, tone: 'ok',
  actionLabel: 'Open queue', onaction: () => { location.hash = '#/activity/queue'; },
});

/** A queue download's torrent: its record and, when one is stored, its magnet ('' otherwise). */
export interface QueueTorrentView { torrent?: QueueTorrent; magnet: string }

/** Reads a queue download and, when it has a stored magnet, the magnet too. */
export async function loadQueueTorrent(api: Client, downloadId: number | string, signal?: AbortSignal): Promise<QueueTorrentView> {
  const d = await api.get<Download>(`queue/${downloadId}`, undefined, signal);
  const torrent = d.torrent || undefined;
  if (!torrent?.magnetAvailable) return { torrent, magnet: '' };
  return { torrent, magnet: (await api.get<TorrentDetail>(`torrents/${torrent.id}`, undefined, signal)).magnet || '' };
}

// ── cleanup ──────────────────────────────────────────────────────────────────

export const loadCleanup = (api: Client, client: string, check = false, signal?: AbortSignal) =>
  api.get<CleanupView>('torrents/cleanup', { client, check: check ? 1 : 0 }, signal);

/** The repeat report of one client: what the removal of repeat downloads would do now. */
export const loadRepeats = (api: Client, client: string, signal?: AbortSignal) => api.get<RepeatReport>('torrents/redundant', { client }, signal);

const repeatWords: Record<RepeatGroup, string> = {
  remove: 'Leaves at the next sync',
  waiting: 'Waits for its seeding',
  'needs-assignment': 'Needs a library item',
  kept: 'Kept',
};

/** The words of a repeat report group. */
export const repeatGroupLabel = (g: RepeatGroup) => repeatWords[g];

/** The line above the repeat report: whether the removal runs on its own, and how many leave. */
export function repeatSummary(r: RepeatReport, client: string): string {
  const auto = r.clients.find((c) => c.client === client)?.automatic;
  const leaving = r.totals.remove?.count || 0;
  const head = auto ? 'Repeat downloads leave the client on their own.' : 'Repeat removal is off for this client: this is what it would do.';
  return `${head} ${plural(leaving, 'torrent')} ${auto ? (leaving === 1 ? 'leaves' : 'leave') : 'would leave'} at the next sync.`;
}

export type CleanupAnswer = { changed: false; result: CleanupResult } | { changed: true; removable: number };

/**
 * Removes a group's removable torrents. `expect` is the count the owner confirmed: when the group changed
 * since it was shown, nothing is removed and the answer carries the new count to ask again with.
 */
export async function confirmCleanup(api: Client, client: string, group: CleanupGroupKey, expect: number, only?: number[]): Promise<CleanupAnswer> {
  try {
    const result = await api.post<CleanupResult>(`torrents/cleanup/${group}`, only ? { client, expect, only } : { client, expect });
    return { changed: false, result };
  } catch (e) {
    if (e instanceof ApiError && e.status === 409 && e.code === 'cleanup_changed') {
      // the client takes the code from this error object, so it is always there
      const inner = e.body.error as { removable?: number };
      return { changed: true, removable: Number(e.body.removable ?? (inner.removable || 0)) };
    }
    throw e;
  }
}

const groupCopy: Record<CleanupGroupKey, { title: string; description: string }> = {
  'imported-stopped': {
    title: 'Imported and finished',
    description: 'lootarr imported these and the client finished seeding them, or they waited for a seeding slot past the limit.',
  },
  'given-up': {
    title: 'Given up',
    description: 'Downloads lootarr gave up on, removed, or replaced with a later release.',
  },
  'stuck-untracked': {
    title: 'Stuck, added outside lootarr',
    description: 'Torrents added to the client by hand or by another app that stalled, lost their files or report an error.',
  },
  'finished-untracked': {
    title: 'Finished, added outside lootarr',
    description: 'Torrents added to the client by hand or by another app that finished downloading.',
  },
};

export const cleanupGroupCopy = (key: CleanupGroupKey) => groupCopy[key] || { title: key, description: '' };

/** What confirming a group does, in order. */
export const cleanupConsequences = (count: number, client: string): string[] => [
  'Stores the magnet of every torrent first, so any of them can come back',
  `Removes ${plural(count, 'torrent')} from ${client}`,
  'Deletes a torrent\'s files only where the library holds its own copy; library files always stay',
];

/** The toast after a cleanup. */
export function cleanupNotice(r: CleanupResult): Notice {
  const rest = [r.kept ? `${formatCount(r.kept)} kept` : '', r.failed ? `${formatCount(r.failed)} failed` : ''].filter(Boolean).join(' · ');
  const detail = r.failed ? `${rest}: see the results.` : rest ? `${rest}.` : undefined;
  return { message: `Removed ${plural(r.removed, 'torrent')}`, detail, tone: r.failed ? 'warn' : 'ok' };
}

// ── offers ───────────────────────────────────────────────────────────────────

/** Offers in a state ("open", or "all"). */
export async function loadOffers(api: Client, state = 'open', signal?: AbortSignal): Promise<TorrentOffer[]> {
  const r = await api.get<TorrentOffer[] | { items: TorrentOffer[] | null }>('torrents/offers', { state }, signal);
  return Array.isArray(r) ? r : (r?.items || []);
}

/** Accept re-downloads (and answers the download); dismiss closes the offer. */
export function answerOffer(api: Client, id: number, accept: true): Promise<Readd>;
export function answerOffer(api: Client, id: number, accept: false): Promise<undefined>;
export function answerOffer(api: Client, id: number, accept: boolean): Promise<Readd | undefined>;
export function answerOffer(api: Client, id: number, accept: boolean): Promise<Readd | undefined> {
  return api.post<Readd | undefined>(`torrents/offers/${id}/${accept ? 'accept' : 'dismiss'}`);
}

// ── download clients ─────────────────────────────────────────────────────────

export const loadDownloaders = (api: Client, signal?: AbortSignal) => api.list<DownloaderView>('downloaders', undefined, signal);
export const loadDownloader = (api: Client, key: string, signal?: AbortSignal) => api.get<DownloaderView>(`downloaders/${encodeURIComponent(key)}`, undefined, signal);

const supported = (c: DownloaderView) => !!c.lifecycle?.supported;

/** The banner naming clients that cannot report their torrents; undefined when every client can. */
export function unsupportedBanner(clients: DownloaderView[]): string | undefined {
  const off = clients.filter((c) => !supported(c)).map((c) => c.name || c.key);
  if (!off.length) return undefined;
  const lead = off.length === 1 ? `${off[0]} cannot report its torrents, so lootarr leaves it as it is.` : `${joinNames(off)} cannot report their torrents, so lootarr leaves them as they are.`;
  return off.length < clients.length ? `${lead} Archive, cleanup and re-download cover the other clients.` : lead;
}

/** The clients the cleanup can work on. */
export const lifecycleClients = (clients: DownloaderView[]) => clients.filter(supported);

/** The seeding-queue limit in effect: "2d (from the client)", "Off". */
export function seedLimitText(l: DownloaderLifecycle): string {
  const fromClient = l.seedQueueLimit === 'client';
  if (!l.effectiveSeedQueueLimit) return fromClient ? 'Off: the client sets no limit' : 'Off';
  const d = formatDuration(l.effectiveSeedQueueLimit);
  return fromClient ? `${d} (from the client)` : d;
}

const notSupported: Property = { key: 'support', label: 'Torrent lifecycle', value: 'Not supported: the client cannot report its torrents' };

/** The client's lifecycle support and effective settings, for its settings page. */
export function lifecycleFacts(l: DownloaderLifecycle | null | undefined): Property[] {
  if (!l?.supported) return [notSupported];
  return [
    { key: 'support', label: 'Torrent lifecycle', value: 'Supported' },
    { key: 'auto', label: 'Remove finished torrents', value: l.autoRemove ? 'On: imported torrents leave the client once it stops them' : 'Off: torrents stay until a cleanup' },
    { key: 'keep', label: 'Kept seeding', value: (l.keepSeeding || []).join(', ') },
    { key: 'limit', label: 'Seeding-queue limit', value: seedLimitText(l) },
    { key: 'archived', label: 'Archived torrents', value: l.backfilled ? formatCount(l.archived) : `${formatCount(l.archived)} · the first sync is still reading the client` },
    ...(l.lastSync ? [{ key: 'sync', label: 'Last sync', value: l.lastSync, custom: true }] : []),
    ...(l.lastError ? [{ key: 'error', label: 'Last sync error', value: l.lastError }] : []),
  ];
}

// ── history ──────────────────────────────────────────────────────────────────

/** What a RemovalNote shows. */
export interface RemovalNoteData { at: string; client: string; reason: string; by: string; filesRemoved: number; filesKept: number }

const causeWords: Record<string, string> = {
  imported_stopped: 'imported and stopped',
  seed_queue_expired: 'imported, waited for a seeding slot past the limit',
  given_up: 'lootarr gave up on this download',
  cleanup: 'cleanup',
  redundant: 'repeat download: the library already has it',
};
const byWords: Record<string, string> = { user: 'you', automation: 'automation', system: 'lootarr' };

/** A removal's reason: the stated one, else its cause in words. */
const reasonText = (reason: string, cause: string) => reason || causeWords[cause] || '';
/** Who removed it, in words. */
const byWord = (by: string) => byWords[by] || by;

/** The note of a torrent record's removal, worded as the History rows are. */
export const removalNote = (rm: TorrentRemoval, client: string): RemovalNoteData => ({
  at: rm.at, client, reason: reasonText(rm.reason, rm.cause), by: byWord(rm.by), filesRemoved: rm.filesRemoved, filesKept: rm.filesKept,
});

/** An archive record as the archive table shows it: its removal worded for the owner. */
export const archiveRow = (r: TorrentRecord) => (r.removal ? { ...r, removal: removalNote(r.removal, r.client) } : r);

const str = (v: unknown) => (typeof v === 'string' ? v : '');
const num = (v: unknown) => (typeof v === 'number' ? v : 0);

/**
 * The removal note of a History row: a torrent that left its client (torrent.removed), or a removed download
 * that reports the files it deleted and kept. Other rows have none.
 */
export function removalNoteOf(ev: LiveEvent): RemovalNoteData | undefined {
  const d = ev.data || {};
  const party = removalParty(ev.type, d);
  if (!party) return undefined;
  return {
    at: ev.occurredAt,
    client: party.client,
    reason: reasonText(str(d.reason), str(d.cause)),
    by: byWord(party.by || ev.actor),
    filesRemoved: num(d.filesRemoved),
    filesKept: num(d.filesKept),
  };
}

/**
 * Who asked for a removal and from which client, as each removal event names them: a torrent.removed event, or a
 * download.removed event that reports its files. Other events name no removal.
 */
function removalParty(type: string, d: Record<string, unknown>): { by: string; client: string } | undefined {
  if (type === 'torrent.removed') return { by: str(d.by), client: str(d.client) };
  if (type === 'download.removed' && ('filesRemoved' in d || 'filesKept' in d)) return { by: str(d.requestedBy), client: str(d.downloader) };
  return undefined;
}

/** The line under a History entry in an item's timeline: the removal note's words (the timeline names who), else the event's detail. */
export function historyDetail(ev: LiveEvent): string | undefined {
  const note = removalNoteOf(ev);
  return note ? removalText({ ...note, by: '' }) : eventDetail(ev);
}
