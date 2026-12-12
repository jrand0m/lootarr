// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Assigning stuck downloads: the API calls and the result summary the Queue uses.
import { ApiError, type Client } from './api/client';
import type { MediaKind } from '../lib/tokens';
import { toneOf, type Attention, type AdoptRequest, type AssignOptions, type AssignRequest, type AssignResult, type AssignStatus, type UntrackedList } from '../lib/assign/model';

export * from '../lib/assign/model';

/** The server takes this many downloads per request. */
export const maxAssign = 100;

export const assignOptions = (api: Client, id: number | string, kind?: MediaKind, q?: string, signal?: AbortSignal) =>
  api.get<AssignOptions>(`queue/${id}/assign`, { kind, q: q || undefined }, signal);

/** Client downloads lootarr has no record of. */
export const untracked = (api: Client, signal?: AbortSignal) => api.get<UntrackedList>('queue/untracked', undefined, signal);

const adoptPath = (client: string, id: string) => `downloaders/${encodeURIComponent(client)}/torrents/${encodeURIComponent(id)}/adopt`;

export const adoptOptions = (api: Client, client: string, id: string, kind?: MediaKind, q?: string, signal?: AbortSignal) =>
  api.get<AssignOptions>(adoptPath(client, id), { kind, q: q || undefined }, signal);

/** Adopts an untracked download; "no single match" comes back as a result that needs a choice. */
export async function adopt(api: Client, client: string, id: string, req: AdoptRequest): Promise<AssignResult> {
  try {
    return await api.post<AssignResult>(adoptPath(client, id), req);
  } catch (e) {
    if (e instanceof ApiError && e.code === 'no_match') return { ...(e.body.result as AssignResult), message: e.message };
    throw e;
  }
}

/** Assigns in requests of at most maxAssign downloads; results keep the targets' order. */
export async function assign(api: Client, req: AssignRequest): Promise<AssignResult[]> {
  const out: AssignResult[] = [];
  for (const part of chunk(req.targets, maxAssign)) {
    const r = await api.post<{ results: AssignResult[] }>('queue/assign', { ...req, targets: part });
    out.push(...r.results);
  }
  return out;
}

export function chunk<T>(list: T[], size: number): T[][] {
  const out: T[][] = [];
  for (let i = 0; i < list.length; i += size) out.push(list.slice(i, i + size));
  return out;
}

/** Downloads that need the owner. */
export const attentionCount = (rows: { attention?: Attention }[]) => rows.filter((r) => r.attention).length;

export interface ResultSummary { message: string; detail?: string; tone: 'ok' | 'warn' | 'error' }

/** One toast line for a batch of results. */
export function resultSummary(results: AssignResult[]): ResultSummary {
  const n = (s: AssignStatus) => results.filter((r) => r.status === s).length;
  const done = n('assigned'), ask = n('needs-confirmation'), failed = n('failed');
  if (results.length === 1) {
    const r = results[0];
    return { message: r.status === 'assigned' ? 'Assigned' : r.status === 'failed' ? 'Not assigned' : 'Needs your choice', detail: r.message, tone: toneOf(r.status) };
  }
  const detail = [ask ? `${ask} need your choice` : '', failed ? `${failed} failed` : ''].filter(Boolean).join(' · ') || undefined;
  return { message: `Assigned ${done} of ${results.length}`, detail, tone: failed ? 'error' : ask ? 'warn' : 'ok' };
}

