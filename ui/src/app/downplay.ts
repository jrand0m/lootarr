// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// "Downplay the stalled": downloads that hold a client's active slots without delivering go to the bottom of
// its queue and the next in line move up. The server does the work; this formats what it did and orders the
// Queue rows by the client queue.
import type { Client } from './api/client';
import type { DownplayResult, QueueOrder } from './api/types';

export const downplay = (api: Client) => api.post<DownplayResult>('queue/downplay');
export const loadOrder = (api: Client, signal?: AbortSignal) => api.get<QueueOrder>('queue/order', undefined, signal);

export interface DownplayNotice { message: string; detail: string; tone: 'ok' | 'info' | 'warn' }

/** Why a client was left out, in words; an unknown reason as the server gave it. */
const skipReason = (s: string) => (s === 'unreachable' ? 'could not be reached' : s === 'no queue' ? 'keeps no queue lootarr can reorder' : s);

/** The result toast: "Downplayed 7 · moved up 7", what that means, and the clients left out. */
export function downplayNotice(r: DownplayResult): DownplayNotice {
  const kib = `${r.thresholdKiB} KiB/s`;
  let detail = `Every running download is at ${kib} or faster, or started less than 10 minutes ago.`;
  if (r.downplayed) {
    detail = `Downloads under ${kib} went to the bottom of the client queue; ` +
      (r.promoted ? `the next ${r.promoted === 1 ? '' : `${r.promoted} `}in line moved to the top.` : 'nothing was waiting to take their place.');
  }
  const skipped = r.clients.filter((c) => c.skipped).map((c) => `${c.downloader} (${skipReason(c.skipped!)})`);
  if (skipped.length) detail += ` Skipped ${skipped.join(', ')}.`;
  return {
    message: r.downplayed ? `Downplayed ${r.downplayed} · moved up ${r.promoted}` : 'Nothing to downplay',
    detail,
    tone: skipped.length ? 'warn' : r.downplayed ? 'ok' : 'info',
  };
}

/** Why the button is off, or undefined when it can run (also while the order is still loading). */
export function downplayBlocked(order: QueueOrder | undefined): string | undefined {
  if (!order || order.clients.some((c) => c.queue)) return undefined;
  if (!order.clients.length) return 'Nothing is waiting in a download client right now.';
  return 'No download client keeps a queue lootarr can reorder. Turn on queueing in the client to use this.';
}

export interface Ordered { position?: number; downplayed?: boolean }

/**
 * Rows with their client queue position and downplay mark, positioned rows first by position (then client),
 * reversed for a descending sort; the rest after them in their own order.
 */
export function withOrder<T extends { id: string }>(rows: T[], order: QueueOrder | undefined, clientOf: (r: T) => string, direction: 'asc' | 'desc' = 'asc'): (T & Ordered)[] {
  const byId = new Map(order?.items.map((i) => [String(i.id), i]));
  const out = rows.map((r): T & Ordered => {
    const o = byId.get(r.id);
    return o ? { ...r, position: o.position, downplayed: !!o.downplayed } : { ...r, position: undefined, downplayed: undefined };
  });
  const placed = out.filter((r): r is T & Required<Ordered> => r.position !== undefined)
    .sort((a, b) => a.position - b.position || clientOf(a).localeCompare(clientOf(b)));
  if (direction === 'desc') placed.reverse();
  return [...placed, ...out.filter((r) => r.position === undefined)];
}
