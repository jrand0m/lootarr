// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Assigning a download to a kind and library items: the wire shapes the assign components show,
// and the pure helpers that word them. The API calls live with the app.
import type { MediaKind } from '../tokens';

export type AttentionReason = 'kind-off' | 'unlinked' | 'foreign-category' | 'import-blocked' | 'untracked';
/** Why lootarr will not process a download on its own (GET /queue). */
export interface Attention { reason: AttentionReason; message: string; assignable: boolean }

export interface AssignRef { kind: MediaKind; id: number; variant?: string }
export interface AssignUnit { item: AssignRef; season: number; number: number; label: string; proposed: boolean }
export interface AssignCandidate {
  item: AssignRef;
  title: string;
  year?: number;
  /** The artist of an album. */
  subtitle?: string;
  /** The release name names it. */
  exact: boolean;
  /** What the download is linked to when this candidate is picked. */
  links: AssignRef[];
  /** A series' episodes. */
  units?: AssignUnit[];
}
export type KindMode = 'active' | 'shadow' | 'disabled';
export interface KindChoice { kind: MediaKind; category: string; mode: KindMode; unavailable?: string }
export interface ParsedName { title: string; year?: number; seasons?: number[]; episodes?: number[]; artist?: string; album?: string }
export interface AssignOptions {
  download: number;
  title: string;
  downloader: string;
  category: string;
  attention?: Attention;
  kind: MediaKind;
  kinds: KindChoice[];
  parsed: ParsedName;
  candidates: AssignCandidate[];
}
export interface AssignTarget { id: number; items?: AssignRef[]; /** Link nothing, only re-file. */ unlinked?: boolean }
export interface AssignRequest { kind: MediaKind; targets: AssignTarget[]; confirm?: boolean; dryRun?: boolean }
/** A download its client holds that lootarr has no record of. */
export interface Untracked {
  client: string;
  id: string;
  name: string;
  category?: string;
  state: string;
  progress: number;
  size?: number;
  /** The likely kind. */
  kind: MediaKind;
  attention: Attention;
}
export interface UntrackedList { items: Untracked[]; unreachable?: string[] }
export interface AdoptRequest { kind: MediaKind; items?: AssignRef[]; dryRun?: boolean }

export type AssignStatus = 'assigned' | 'planned' | 'needs-confirmation' | 'failed';
export interface AssignResult {
  id: number;
  status: AssignStatus;
  category?: string;
  links: AssignRef[];
  imported?: boolean;
  message: string;
  candidates?: AssignCandidate[];
}

export const kindNames: Record<MediaKind, string> = { movie: 'Movies', tv: 'TV', music: 'Music', book: 'Books' };

/** "S02 · 10 episodes", "S02E03", "S01–S02 · 20 episodes", "3 episodes" for the picked units of a series. */
export function episodeSummary(units: AssignUnit[], picked: ReadonlySet<number>): string {
  const on = units.filter((u) => picked.has(u.item.id));
  if (!on.length) return 'No episodes';
  if (on.length === 1) return `S${pad(on[0].season)}E${pad(on[0].number)}`;
  const seasons = [...new Set(on.map((u) => u.season))].sort((a, b) => a - b);
  const span = seasons.length === 1 ? `S${pad(seasons[0])}` : `S${pad(seasons[0])}–S${pad(seasons[seasons.length - 1])}`;
  return `${span} · ${on.length} episodes`;
}

const pad = (n: number) => String(n).padStart(2, '0');

/** Seasons of a series' units in order, each with its units. */
export function seasonsOf(units: AssignUnit[]): { season: number; units: AssignUnit[] }[] {
  const by = new Map<number, AssignUnit[]>();
  for (const u of units) {
    const list = by.get(u.season);
    if (list) list.push(u);
    else by.set(u.season, [u]);
  }
  return [...by.entries()].sort(([a], [b]) => a - b).map(([season, list]) => ({ season, units: list }));
}

/** What the release name says, in one line: "Show Name · S02", "Artist – Album · 2001". */
export function parsedLine(p: ParsedName): string {
  const name = p.artist || p.album ? [p.artist, p.album].filter(Boolean).join(' – ') : p.title;
  const parts = [name || 'No title found'];
  if (p.seasons?.length) parts.push(p.episodes?.length ? p.episodes.map((e) => `S${pad(p.seasons![0])}E${pad(e)}`).join(', ') : p.seasons.map((s) => `S${pad(s)}`).join(', '));
  if (p.year) parts.push(String(p.year));
  return parts.join(' · ');
}

export function toneOf(s: AssignStatus): 'ok' | 'warn' | 'error' {
  return s === 'failed' ? 'error' : s === 'needs-confirmation' ? 'warn' : 'ok';
}

/** The kind's label with its mode: "Music (shadow)". */
export function kindChoiceLabel(k: KindChoice): string {
  return k.mode === 'active' ? kindNames[k.kind] : `${kindNames[k.kind]} (${k.mode})`;
}

/** Why a kind cannot be picked, or undefined. */
export function kindBlocked(k: KindChoice): string | undefined {
  if (k.unavailable) return k.unavailable;
  if (k.mode === 'disabled') return `${kindNames[k.kind]} is turned off`;
  return undefined;
}
