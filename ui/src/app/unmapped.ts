// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Library › Unmapped files: pure helpers for grouping, copy, bulk batches and outcome summaries.
import type { MatchCandidate } from '../lib/components/molecules/MatchSuggestion/MatchSuggestion.svelte';
import type { PickerOption } from '../lib/components/molecules/AsyncPicker/AsyncPicker.svelte';
import type { FilterOption } from '../lib/filters/url';
import type { MediaKind } from '../lib/tokens';
import { lookupStatus, vocabulary } from '../lib/status/vocabulary';
import type { AdoptOutcome, AdoptResult, IgnoreResult, ItemRef, LibraryItem, Suggestion, UnmappedEntry, UnmappedSummary } from './api/types';

/** The most a bulk request carries. */
export const BATCH = 100;

const files = (n: number) => `${n} ${n === 1 ? 'file' : 'files'}`;

export interface UnmappedRow extends UnmappedEntry {
  /** The folder the row sits in: its root joined with its folder. */
  group: string;
  /** The first row of its folder. */
  groupStart: boolean;
  /** Rows in its folder. */
  groupSize: number;
}

const groupOf = (e: UnmappedEntry) => (e.folder ? `${e.root}/${e.folder}` : e.root);

/** Rows with each folder's files together, folders in the order they first appear. */
export function groupRows(entries: UnmappedEntry[]): UnmappedRow[] {
  const groups = new Map<string, UnmappedEntry[]>();
  for (const e of entries) {
    const g = groupOf(e);
    const list = groups.get(g);
    if (list) list.push(e);
    else groups.set(g, [e]);
  }
  return [...groups].flatMap(([group, list]) => list.map((e, i) => ({ ...e, group, groupStart: i === 0, groupSize: list.length })));
}

export type ConfidenceFacet = 'high' | 'medium' | 'low' | 'none';
export const confidenceOf = (e: UnmappedEntry): ConfidenceFacet => e.suggestions?.[0]?.confidence || 'none';

/** "17 min ago", "2 h ago", "3 d ago". */
export function scanAge(at: string, now: Date): string {
  const min = Math.round((now.getTime() - new Date(at).getTime()) / 60_000);
  if (min < 1) return 'just now';
  if (min < 60) return `${min} min ago`;
  return min < 24 * 60 ? `${Math.round(min / 60)} h ago` : `${Math.round(min / (24 * 60))} d ago`;
}

/** "37 files in 3 root folders · last scan 2 h ago". */
export function describeList(s: UnmappedSummary | undefined, now: Date): string | undefined {
  if (!s) return undefined;
  const roots = s.roots.length;
  const scan = s.lastScan ? `last scan ${scanAge(s.lastScan.at, now)}` : 'not scanned yet';
  return `${files(s.count)} in ${roots} root ${roots === 1 ? 'folder' : 'folders'} · ${scan}`;
}

/** The empty list's title and next step. */
export function emptyCopy(s: UnmappedSummary | undefined): { title: string; body: string } {
  if (!s?.lastScan) {
    return { title: 'Not scanned yet', body: 'lootarr looks through your root folders on a schedule. Scan now to see the files that belong to no item.' };
  }
  return { title: 'Every file in your root folders belongs to an item.', body: 'Files you copy into a root folder by hand show up here after the next scan.' };
}

export function batches<T>(list: T[], size = BATCH): T[][] {
  const out: T[][] = [];
  for (let i = 0; i < list.length; i += size) out.push(list.slice(i, i + size));
  return out;
}

const stayed: Partial<Record<AdoptOutcome, string>> = {
  'state-changed': 'changed on disk since the scan', 'no-suggestion': 'no item picked', 'kind-inactive': 'media kind is off', failed: 'could not link',
};

/** One toast for an adoption; files whose items already have one wait for the replace confirm. */
export function adoptSummary(results: AdoptResult[]): { message: string; detail?: string; tone: 'ok' | 'info' | 'warn' | 'error' } {
  const count = (o: AdoptOutcome) => results.filter((r) => r.outcome === o).length;
  const would = count('would-adopt');
  if (would) return { message: `Would adopt ${files(would)}`, detail: 'Shadow mode: nothing changed.', tone: 'info' };
  const done = count('adopted');
  const left = results.filter((r) => r.outcome !== 'adopted' && r.outcome !== 'occupied');
  const message = `Adopted ${files(done)}`;
  if (left.length) {
    const why = [...new Set(left.map((r) => r.message || stayed[r.outcome]))].join('; ');
    return { message, detail: `${left.length} stayed: ${why}.`, tone: done ? 'warn' : 'error' };
  }
  return { message, detail: undefined, tone: done ? 'ok' : 'info' };
}

export const occupiedIds = (results: AdoptResult[]): number[] => results.filter((r) => r.outcome === 'occupied').map((r) => r.id);

export function occupiedConfirm(n: number): string {
  return n === 1
    ? '1 item already has a file. Its current file moves to the recycle area.'
    : `${n} items already have a file. Their current files move to the recycle area.`;
}

export function ignoreSummary(results: IgnoreResult[], ignored: boolean): string {
  return ignored ? `Ignored ${files(results.length)}` : `${files(results.length)} ${results.length === 1 ? 'is' : 'are'} listed again`;
}

/** The screen of an item, when it has one of its own (episodes and tracks link through their parents). */
export function itemHref(ref: ItemRef & { variant?: string }): string | undefined {
  if (ref.kind === 'movie') return `#/library/movies/${ref.id}`;
  if (ref.kind === 'tv' && ref.variant === 'series') return `#/library/tv/${ref.id}`;
  if (ref.kind === 'music' && ref.variant === 'album') return `#/library/music/albums/${ref.id}`;
  if (ref.kind === 'music' && ref.variant === 'artist') return `#/library/music/${ref.id}`;
  return undefined;
}

export function candidate(s: Suggestion, kind: MediaKind): MatchCandidate {
  return {
    label: s.label, href: s.items.length === 1 ? itemHref(s.items[0].ref) : undefined, kind,
    confidence: s.confidence || 'none', reasons: s.reasons || [], hasFile: s.hasFile,
  };
}

/** A stable key of the items a target links: "tv:7,tv:8". */
export const refsKey = (items: LibraryItem[]): string => items.map((i) => `${i.ref.kind}:${i.ref.id}`).join(',');

export function pickerOptions(list: Suggestion[]): PickerOption[] {
  return list.map((s) => ({
    value: refsKey(s.items), label: s.label, kind: s.items[0]?.ref.kind,
    description: s.confidence ? (lookupStatus('matchConfidence', s.confidence)?.label || s.confidence) : 'Library match',
  }));
}

/** Confidence facet options with the summary's counts. */
export function confidenceOptions(s: UnmappedSummary | undefined): FilterOption[] {
  return (Object.keys(vocabulary.matchConfidence) as ConfidenceFacet[]).map((value) => ({
    value, label: vocabulary.matchConfidence[value].label, count: s?.byConfidence[value],
  }));
}

/** The item refs of a picked option's value ("tv:7,tv:8"). */
export function parseRefs(key: string): ItemRef[] {
  return key ? key.split(',').map((p) => {
    const [kind, id] = p.split(':');
    return { kind: kind as MediaKind, id: Number(id) };
  }) : [];
}
