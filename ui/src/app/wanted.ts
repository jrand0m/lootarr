// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// The Wanted lists: Missing and Cutoff unmet share one screen per kind; the reason comes from the
// screen name. Copy, endpoints, the search-all budget and bounded parallel searches. Pure.
import type { QualityChoices, SearchState, SearchSummary, WantedKind, WantedSummary } from './api/types';
import type { ToastInput } from '../lib/toast/toasts.svelte';
import { count, inQueueNote } from './tv';

export type WantedReason = 'missing' | 'cutoff_unmet';

/** `cutoff`, `cutoffTv` and `cutoffMusic` list items below cutoff; the rest list missing ones. */
export const reasonOf = (screen: string | undefined): WantedReason => (screen?.startsWith('cutoff') ? 'cutoff_unmet' : 'missing');

export interface WantedCopy {
  title: string;
  noun: string;
  endpoint: string;
  emptyTitle: string;
  emptyBody: string;
  /** "3 monitored movies with no file yet"; `more` when further pages exist. */
  describe: (n: number, more: boolean) => string;
}

const nouns: Record<WantedKind, string> = { movie: 'movie', tv: 'episode', music: 'album' };
const endpoints: Record<WantedKind, string> = { movie: '', tv: '/episodes', music: '/albums' };
const paths: Record<WantedKind, string> = { movie: '', tv: '/tv', music: '/music' };
const missingEmpty: Record<WantedKind, [string, string]> = {
  movie: ['Everything wanted is in the library', 'Movies appear here when they become available and are not on disk yet.'],
  tv: ['No episodes are missing', 'Monitored episodes appear here once they have aired and are not on disk yet.'],
  music: ['No albums are missing', 'Monitored albums appear here once they are out and some of their tracks are not on disk yet.'],
};
const missingWhat: Record<WantedKind, string> = { movie: 'with no file yet', tv: 'aired with no file yet', music: 'out with tracks still missing' };

export function wantedCopy(reason: WantedReason, kind: WantedKind): WantedCopy {
  const noun = nouns[kind];
  const many = (n: number, more: boolean) => `${more ? `${n}+ ${noun}s` : count(n, noun)}`;
  if (reason === 'cutoff_unmet') {
    return {
      title: 'Cutoff unmet', noun, endpoint: `wanted/cutoff${endpoints[kind]}`, emptyTitle: 'Everything you have meets its cutoff.',
      emptyBody: `${noun[0].toUpperCase()}${noun.slice(1)}s appear here while their files are below the quality their profile works towards.`,
      describe: (n, more) => `${many(n, more)} below ${n === 1 && !more ? 'its' : 'their'} quality cutoff`,
    };
  }
  const [emptyTitle, emptyBody] = missingEmpty[kind];
  return {
    title: 'Missing', noun, endpoint: `wanted/missing${endpoints[kind]}`, emptyTitle, emptyBody,
    describe: (n, more) => `${more ? `${n}+ monitored ${noun}s` : count(n, `monitored ${noun}`)} ${missingWhat[kind]}`,
  };
}

/** The screen of a kind in the same list: `/wanted/cutoff/tv`. */
export const wantedPath = (reason: WantedReason, kind: WantedKind) => `/wanted/${reason === 'missing' ? 'missing' : 'cutoff'}${paths[kind]}`;

const searchRoots: Record<WantedKind, string> = { movie: 'movies', tv: 'episodes', music: 'albums' };
/** The per-item search endpoint. */
export const searchPath = (kind: WantedKind, id: number) => `${searchRoots[kind]}/${id}/search`;

/** Whether "Search all" asks first (above one backlog run) and how long the backlog would take. */
export function budgetEstimate(n: number, backlog: WantedSummary['backlog']): { confirm: boolean; hours: number } {
  return { confirm: n > backlog.perRun, hours: Math.ceil((Math.ceil(n / backlog.perRun) * backlog.intervalSeconds) / 3600) };
}

/** "12 found, 0 accepted", "Grabbed …" or "Never searched". */
export function lastResultText(s: SearchState | undefined): string {
  if (!s?.lastSearched) return 'Never searched';
  const r = s.lastResult;
  if (!r) return 'Searched';
  return r.grabbed ? `Grabbed ${r.grabbed}` : `${r.releases} found, ${r.accepted} accepted`;
}

/** Display names of a kind's qualities (TV shares the movie list); unknown ids stay as they are. */
export function qualityNames(choices: QualityChoices | undefined, kind: WantedKind): (id: string) => string {
  const names = new Map((choices?.qualities[kind === 'music' ? 'music' : 'movie'] ?? []).map((q) => [q.id, q.name]));
  return (id) => names.get(id) ?? id;
}

/** Runs `run` for every id, at most `concurrency` at once; the results keep the ids' order. */
export async function searchMany<T>(ids: number[], run: (id: number) => Promise<T>, concurrency = 4): Promise<PromiseSettledResult<T>[]> {
  const out: PromiseSettledResult<T>[] = new Array(ids.length);
  let next = 0;
  const worker = async () => {
    while (next < ids.length) {
      const i = next++;
      try {
        out[i] = { status: 'fulfilled', value: await run(ids[i]) };
      } catch (reason) {
        out[i] = { status: 'rejected', reason };
      }
    }
  };
  await Promise.all(Array.from({ length: Math.min(concurrency, ids.length) }, worker));
  return out;
}

/** The outcome of a batch of searches as a toast (without its "Open queue" action). */
export function searchToast(noun: string, results: PromiseSettledResult<SearchSummary>[]): ToastInput & { grabbed: number } {
  const ok = results.flatMap((r) => (r.status === 'fulfilled' ? [r.value] : []));
  const grabbed = ok.filter((s) => s.grabbed).length;
  const shadowed = ok.filter((s) => s.shadowed).length;
  const inQueue = ok.reduce((n, s) => n + (s.inQueue ?? 0), 0);
  const failed = results.length - ok.length;
  const rest = grabbed + shadowed + inQueue < results.length;
  const detail = [
    failed ? `${count(failed, 'search', 'searches')} failed; check System › Health.` : rest ? 'The rest had no release good enough yet; lootarr keeps watching the feeds.' : undefined,
    shadowed ? `${shadowed} would be grabbed outside shadow mode.` : undefined,
    inQueueNote(inQueue),
  ].filter(Boolean).join(' ');
  return {
    message: `Searched ${count(results.length, noun)}: ${grabbed} grabbed`, detail: detail || undefined,
    tone: failed ? 'warn' : grabbed ? 'ok' : 'info', grabbed,
  };
}
