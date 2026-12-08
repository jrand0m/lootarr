// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// A profile provider's plan → PlanDiff groups, and the adoption choices. Pure.
import type { PlanGroup, PlanOp } from '../../../../lib/components/organisms/PlanDiff/PlanDiff.svelte';
import type { AdoptionCandidate, ProviderEntry, ProviderPlan } from '../../../api/types';

const text = (v: unknown): string | null => (v === undefined || v === null ? null : typeof v === 'string' ? v : JSON.stringify(v));

const items = (n: number) => `${n} ${n === 1 ? 'item' : 'items'}`;

/** One plan entry as a PlanDiff operation; unchanged entries are left out. */
export function planOp(e: ProviderEntry): PlanOp | undefined {
  const base = { id: `${e.type}:${e.key}`, name: e.name };
  switch (e.action) {
    case 'create': return { ...base, op: 'create' };
    case 'update': return { ...base, op: 'update', fields: (e.changes ?? []).map((c) => ({ path: c.path, before: text(c.before), after: text(c.after) })) };
    case 'retire': return { ...base, op: 'prune', reason: 'No longer generated and not used: deleted.' };
    case 'retireKeep': return { ...base, op: 'deferred', reason: `No longer generated but used by ${items(e.usedBy)}: kept as yours.` };
    case 'detached': return { ...base, op: 'skip', reason: 'Detached: you own it, so it is not maintained.' };
    case 'config': return { ...base, op: 'skip', reason: 'Set in the config file, which wins.' };
  }
  return undefined;
}

/** The plan grouped for PlanDiff: profiles first, then formats. */
export function planGroups(p: ProviderPlan | undefined): PlanGroup[] {
  const of = (t: ProviderEntry['type']) => (p?.entries ?? []).filter((e) => e.type === t).map(planOp).filter((o): o is PlanOp => !!o);
  return [{ type: 'Quality profiles', ops: of('profile') }, { type: 'Custom formats', ops: of('format') }];
}

export type AdoptAction = 'keep' | 'adopt' | 'replace';

/** The owner's choices, keyed by candidate ("declared|target"); Keep is the default. */
export const candidateKey = (c: AdoptionCandidate) => `${c.declaredKey}|${c.targetKey}`;

/** The choices the save sends: only adopt and replace (keep changes nothing). */
export function adoptChoices(cands: AdoptionCandidate[], chosen: Record<string, AdoptAction>) {
  return cands.filter((c) => chosen[candidateKey(c)] && chosen[candidateKey(c)] !== 'keep')
    .map((c) => ({ declaredKey: c.declaredKey, targetKey: c.targetKey, action: chosen[candidateKey(c)] }));
}

/** What a replace moves, in words, for the confirmation. */
export function replaceLines(cands: AdoptionCandidate[], chosen: Record<string, AdoptAction>): string[] {
  return cands.filter((c) => chosen[candidateKey(c)] === 'replace')
    .map((c) => `${items(c.usedBy)} move from ${c.targetName} to ${c.name}; ${c.targetName} stays as it is.`);
}

/** The segments a candidate offers: replace only for profiles. */
export function adoptSegments(c: AdoptionCandidate): { value: AdoptAction; label: string }[] {
  const s: { value: AdoptAction; label: string }[] = [{ value: 'keep', label: 'Keep' }, { value: 'adopt', label: 'Adopt' }];
  return c.type === 'profile' ? [...s, { value: 'replace', label: 'Replace' }] : s;
}

export const matchLabel = (c: AdoptionCandidate) => (c.match === 'sameContent' ? 'Same content' : 'Same name');
