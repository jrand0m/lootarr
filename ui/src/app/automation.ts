// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// The automation screens' model: the rules API, rows for the rule table, the actions filters
// held in the URL, the evidence of one action and the copy of the switch-to-live confirmation.
// Pure apart from the loaders, which only call the API client they are given.
import type { Client, Page } from './api/client';
import type { LiveEvent } from './api/types';
import type { RuleRow, RuleRunRow } from '../lib/components/organisms/RuleTable/RuleTable.svelte';
import type { Evidence, Threshold } from '../lib/components/organisms/EvidencePanel/EvidencePanel.svelte';
import type { ManagedSource } from '../lib/components/atoms/ManagedValue/ManagedValue.svelte';
import type { Property } from '../lib/components/molecules/PropertyList/PropertyList.svelte';
import type { StatusValue } from '../lib/status/vocabulary';

export interface RuleRun {
  id: number;
  ruleId: string;
  mode: string;
  startedAt: string;
  finishedAt?: string;
  counts: Partial<Record<string, number>>;
  status: 'finished' | 'running' | 'interrupted' | string;
}

export interface Rule {
  id: string;
  description: string;
  defaultMode: string;
  mode: string;
  cap: number;
  reversible: boolean;
  subject: string;
  trigger?: string;
  source: string;
  managed?: ManagedSource;
  stored?: { mode: string; setAt: string; used: boolean };
  schedule?: { job: string; intervalSeconds: number; enabled: boolean; nextRun?: string; running: boolean };
  runNow: { available: boolean; reason?: string };
  lastRun?: RuleRun;
  acted24h: number;
}

export interface RuleList { items: Rule[]; acted24h: number }

export interface RuleAction {
  id: number;
  runId: number;
  ruleId: string;
  mode: string;
  candidate: string;
  classification: string;
  evidence?: Record<string, unknown>;
  ops: string[] | null;
  undoAvailable: boolean;
  undoUntil?: string;
  status: string;
  error?: string;
  reason: string;
  links: { download?: number; item?: string };
  ruleKnown: boolean;
  createdAt: string;
  actedAt?: string;
  undoneAt?: string;
}

export interface RunDetail extends RuleRun { rule?: Rule }

export type Tab = 'rules' | 'actions';
export interface ActionFilters { rule?: string; classification?: string; status?: string; since?: string }

export const classifications = ['acted', 'would-act', 'deferred', 'ambiguous'] as const;
export const actionStatuses = ['planned', 'acted', 'failed', 'undone', 'would-act', 'deferred', 'aborted'] as const;
/** Relative ranges the actions filter offers. */
export const sinceRanges: Record<string, number> = { '24h': 24 * 3_600_000, '7d': 7 * 24 * 3_600_000 };

/** The rule list's row of one rule. */
export function toRuleRow(r: Rule): RuleRow {
  return {
    id: r.id, description: r.description, mode: r.mode, source: r.source, managed: r.managed,
    stored: r.stored && { mode: r.stored.mode, used: r.stored.used }, cap: r.cap, reversible: r.reversible, trigger: r.trigger || undefined,
    nextRun: r.schedule?.enabled ? r.schedule.nextRun : undefined, lastRun: r.lastRun && toRunRow(r.lastRun), acted24h: r.acted24h, runNow: r.runNow,
  };
}

export const toRunRow = (run: RuleRun): RuleRunRow => ({ id: run.id, mode: run.mode, status: run.status, startedAt: run.startedAt, counts: run.counts });

/** The tab named in the URL; anything else is the rules tab. */
export const tabOf = (params: URLSearchParams): Tab => (params.get('tab') === 'actions' ? 'actions' : 'rules');

/** The actions filters of the URL; unknown values are dropped. */
export function filtersOf(params: URLSearchParams): ActionFilters {
  const f: ActionFilters = {};
  const rule = params.get('rule');
  const classification = params.get('classification');
  const status = params.get('status');
  const since = params.get('since');
  if (rule) f.rule = rule;
  if (classification && (classifications as readonly string[]).includes(classification)) f.classification = classification;
  if (status && (actionStatuses as readonly string[]).includes(status)) f.status = status;
  if (since && (since in sinceRanges || !Number.isNaN(Date.parse(since)))) f.since = since;
  return f;
}

/** The URL query of a tab and its filters. */
export function automationParams(tab: Tab, f: ActionFilters = {}): URLSearchParams {
  const p = new URLSearchParams();
  if (tab === 'actions') p.set('tab', 'actions');
  for (const [k, v] of Object.entries(f)) if (v) p.set(k, v);
  return p;
}

/** A filter's "since" as the time the server takes: relative ranges count back from now. */
export function sinceTime(since: string | undefined, now: number): string | undefined {
  if (!since) return undefined;
  if (since in sinceRanges) return new Date(now - sinceRanges[since]).toISOString();
  return new Date(since).toISOString();
}

/** The actions query sent to the server. */
export function actionQuery(f: ActionFilters, now: number): Record<string, string | undefined> {
  return { rule: f.rule, classification: f.classification, status: f.status, since: sinceTime(f.since, now) };
}

export const loadRules = (api: Client, signal?: AbortSignal): Promise<RuleList> => api.get<RuleList>('rules', undefined, signal);
export const loadRuns = (api: Client, rule: string, cursor?: string): Promise<Page<RuleRun>> => api.page<RuleRun>('rules/runs', cursor, 50, { rule });
export const loadRun = (api: Client, id: number, signal?: AbortSignal): Promise<RunDetail> => api.get<RunDetail>(`rules/runs/${id}`, undefined, signal);
export const loadActions = (api: Client, q: Record<string, string | number | undefined>, cursor?: string, signal?: AbortSignal) =>
  api.page<RuleAction>('rules/actions', cursor, 200, q, signal);

/** Live updates: the rule list follows every rule event, the actions list what acts or undoes. */
export const RULE_EVENTS = ['rule.*'];
export const ACTION_EVENTS = ['rule.acted', 'rule.undone'];

/** The run an event belongs to, when it names one. */
export const runOf = (ev: LiveEvent): number | undefined => {
  const id = ev.data?.runId;
  return typeof id === 'number' ? id : undefined;
};

/** The page of an item ref ("movie:12"); episodes and unknown kinds have none. */
export function itemHref(ref: string): string | undefined {
  const [kind, id] = ref.split(':');
  if (!/^\d+$/.test(id || '')) return undefined;
  const base: Record<string, string> = { movie: '#/library/movies/', series: '#/library/tv/', artist: '#/library/music/', album: '#/library/music/albums/' };
  return base[kind] ? base[kind] + id : undefined;
}

export const downloadHref = (id: number) => `#/activity/queue?download=${id}`;
/** The download a queue link narrows to (`?download=<id>`), when it names one. */
export function linkedDownload(params: URLSearchParams): number | undefined {
  const id = Number(params.get('download'));
  return Number.isInteger(id) && id > 0 ? id : undefined;
}
export const runHref = (id: number) => `#/activity/automation/runs/${id}`;

/** The links of an action: what it touched and the run it belongs to. */
export function actionLinks(a: RuleAction): { label: string; href: string }[] {
  const out: { label: string; href: string }[] = [];
  if (a.links.download) out.push({ label: 'Open the download', href: downloadHref(a.links.download) });
  const item = a.links.item && itemHref(a.links.item);
  if (item) out.push({ label: 'Open the item', href: item });
  out.push({ label: 'Open the run', href: runHref(a.runId) });
  return out;
}

/** "hoursWithoutProgress" → "Hours without progress". */
export function labelOf(key: string): string {
  const words = key.replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

function textOf(v: unknown): string {
  if (v === null || v === undefined) return '';
  if (typeof v === 'object') return JSON.stringify(v);
  return String(v);
}

/** The thresholds an action crossed: each limit paired with what was seen. */
export function thresholdsOf(evidence: Record<string, unknown> = {}): Threshold[] {
  const limits = (evidence.limits || {}) as Record<string, unknown>;
  return Object.entries(limits).map(([key, limit]) => ({
    label: labelOf(key), limit: textOf(limit), observed: textOf(evidence[key]),
    exceeded: Number(evidence[key]) >= Number(limit),
  }));
}

/** Every other evidence key as a plain fact. */
export function factsOf(evidence: Record<string, unknown> = {}): { label: string; value: string }[] {
  const limits = (evidence.limits || {}) as Record<string, unknown>;
  return Object.entries(evidence)
    .filter(([key]) => key !== 'limits' && !(key in limits))
    .map(([key, v]) => ({ label: labelOf(key), value: textOf(v) }));
}

/** The evidence panel of an action; rule is its rule as listed now (absent when gone). */
export function toEvidence(a: RuleAction, rule?: Rule): Evidence & { facts: { label: string; value: string }[] } {
  const ops = a.ops || [];
  return {
    rule: { id: a.ruleId, name: rule ? rule.description : `${a.ruleId} (no longer available)`, href: rule ? `#/activity/automation?rule=${a.ruleId}` : undefined },
    mode: a.mode as StatusValue<'ruleMode'>,
    classification: a.classification as StatusValue<'classification'>,
    verdict: a.reason,
    thresholds: thresholdsOf(a.evidence),
    facts: factsOf(a.evidence),
    action: ops.length ? { summary: ops.join(', '), verb: 'Acts', at: a.actedAt } : undefined,
    links: actionLinks(a),
    undoUntil: a.undoAvailable ? a.undoUntil : undefined,
  };
}

/** The confirmation before a rule goes live. */
export function liveConfirm(r: Pick<Rule, 'description' | 'cap' | 'reversible' | 'mode'>) {
  const name = r.description.charAt(0).toLowerCase() + r.description.slice(1);
  return {
    title: `Switch ${name} to live?`,
    body: [
      r.description + '.',
      r.cap > 0 ? `It acts on at most ${r.cap} per run.` : 'It acts on every match.',
      r.reversible ? 'Each action can be undone for 30 days.' : 'Its actions cannot be undone.',
    ],
    confirm: 'Switch to live',
    cancel: `Keep ${r.mode === 'off' ? 'off' : 'dry run'}`,
  };
}

/** The dashboard tile of the rule actions of the last day, linking to them. */
export function ruleTile(list: RuleList | undefined, loading: boolean) {
  return {
    label: 'Rule actions, 24 h', value: list ? list.acted24h : null, kind: 'count' as const,
    href: `#/activity/automation?${automationParams('actions', { since: '24h' })}`, linkLabel: 'Review', loading,
  };
}

/** One effective setting of a config section, with where the config sets it. */
export interface Leaf { key: string; value: string; doc: string; managed?: ManagedSource }

export const loadLeaves = (api: Client, signal?: AbortSignal) =>
  api.get<{ items: Leaf[] }>('config/effective', { section: 'automation' }, signal);

/** A setting as a property row: the key, its value with the doc below it, and the lock when managed. */
export const leafProperty = (l: Leaf): Property & { doc: string } => ({
  key: l.key, label: l.key, value: l.value, doc: l.doc, mono: true, custom: true, managed: l.managed,
});
