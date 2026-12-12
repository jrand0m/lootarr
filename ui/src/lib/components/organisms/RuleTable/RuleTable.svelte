<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  RuleTable: every automation rule with what it does, its mode and where that comes from, its
  cap, its last run and what that found, when it runs next (or the event it waits for), how
  often it acted in the last day and Run now. Expanding a row shows the rule's recent runs.
  `compact` (settings) keeps description, mode, cap and schedule and links each row to the
  rule's activity. Keyboard: `r` runs the focused rule.
-->
<script lang="ts" module>
  import type { ManagedSource, StoredMode } from '../../molecules/RuleModeControl/RuleModeControl.svelte';

  export interface RuleRunRow {
    id: number;
    mode: string;
    status: string;
    startedAt: Date | string | number;
    counts: Partial<Record<string, number>>;
  }
  export interface RuleRow {
    id: string;
    description: string;
    mode: string;
    source: string;
    managed?: ManagedSource;
    stored?: StoredMode;
    /** Per run; 0 is no cap. */
    cap: number;
    reversible: boolean;
    /** Plain words for the event an event rule waits for. */
    trigger?: string;
    nextRun?: Date | string | number;
    lastRun?: RuleRunRow;
    acted24h: number;
    runNow: { available: boolean; reason?: string };
  }
</script>

<script lang="ts">
  import DataTable, { type Column } from '../DataTable/DataTable.svelte';
  import Timeline, { type TimelineEntry } from '../Timeline/Timeline.svelte';
  import RuleModeControl, { type RuleMode } from '../../molecules/RuleModeControl/RuleModeControl.svelte';
  import ClassificationCounts from '../../molecules/ClassificationCounts/ClassificationCounts.svelte';
  import Button from '../../atoms/Button/Button.svelte';
  import Tooltip from '../../atoms/Tooltip/Tooltip.svelte';
  import Timestamp from '../../atoms/Timestamp/Timestamp.svelte';
  import Countdown from '../../atoms/Countdown/Countdown.svelte';
  import { lookupStatus } from '../../../status/vocabulary';

  interface Props {
    rules: RuleRow[];
    /** Settings variant: no counts, runs or Run now; rows link to the rule's activity. */
    compact?: boolean;
    loading?: boolean;
    error?: string;
    onretry?: () => void;
    /** Ids of rules whose mode change is saving. */
    busy?: string[];
    /** Recent runs of expanded rules, by rule id; undefined while loading. */
    runs?: Record<string, RuleRunRow[] | undefined>;
    onmodechange?: (rule: RuleRow, mode: RuleMode) => void;
    onmodereset?: (rule: RuleRow) => void;
    onrun?: (rule: RuleRow) => void;
    /** A row was expanded: load its runs. */
    onexpand?: (rule: RuleRow) => void;
    /** Link of a rule's activity. */
    href?: (rule: RuleRow) => string;
    /** Ids of the rules whose runs show. */
    expanded?: string[];
    /** Fixed "now" (ms) for stories and tests. */
    now?: number;
  }
  let {
    rules, compact = false, loading = false, error, onretry, busy = [], runs = {}, onmodechange, onmodereset, onrun, onexpand,
    href = (r) => `#/activity/automation?rule=${encodeURIComponent(r.id)}`, expanded = $bindable([]), now,
  }: Props = $props();

  const full: Column<RuleRow>[] = [
    { id: 'description', label: 'Rule', value: (r) => r.description, phone: 'title' },
    { id: 'mode', label: 'Mode', width: '15rem', value: (r) => r.mode, phone: 'meta' },
    { id: 'cap', label: 'Cap per run', width: '7rem', align: 'end', value: (r) => capText(r.cap), phone: 'hidden' },
    { id: 'last', label: 'Last run', width: '13rem', value: (r) => (r.lastRun ? String(r.lastRun.startedAt) : ''), phone: 'hidden' },
    { id: 'next', label: 'Next run', width: '11rem', value: (r) => r.trigger ?? '', phone: 'hidden' },
    { id: 'acted', label: 'Acted, 24 h', width: '7rem', align: 'end', value: (r) => r.acted24h, phone: 'trailing' },
    { id: 'run', label: 'Run now', width: '7rem', hideLabel: true, phone: 'hidden' },
  ];
  const columns = $derived(compact ? full.filter((c) => ['description', 'mode', 'cap', 'next'].includes(c.id)) : full);

  function capText(cap: number) { return cap > 0 ? String(cap) : 'No cap'; }
  const nowDate = $derived(now === undefined ? undefined : new Date(now));

  function onexpandchange(keys: string[]) {
    for (const k of keys.filter((k) => !expanded.includes(k))) {
      const r = rules.find((x) => x.id === k);
      if (r) onexpand?.(r);
    }
    expanded = keys;
  }

  function runEntries(list: RuleRunRow[]): TimelineEntry[] {
    return list.map((run) => ({
      id: String(run.id), at: run.startedAt, kind: 'attempt', title: `${lookupStatus('ruleMode', run.mode)?.label ?? run.mode} run`,
      status: { family: 'ruleRun', value: run.status },
      detail: summary(run), href: `#/activity/automation/runs/${run.id}`, hrefLabel: 'Open run',
    }));
  }
  function summary(run: RuleRunRow) {
    const parts = Object.entries(run.counts).filter(([, n]) => (n ?? 0) > 0).map(([c, n]) => `${n} ${lookupStatus('classification', c)?.label.toLowerCase() ?? c}`);
    const found = parts.length ? parts.join(', ') : 'Nothing found';
    return found;
  }

  // `r` on a focused row runs that rule.
  function onkeydown(e: KeyboardEvent) {
    if (e.key !== 'r' || e.ctrlKey || e.metaKey || e.altKey || compact) return;
    const row = (e.target as HTMLElement).closest<HTMLElement>('[data-index]');
    if (!row || row !== e.target) return;
    const rule = rules[Number(row.dataset.index)];
    if (rule?.runNow.available) {
      e.preventDefault();
      onrun?.(rule);
    }
  }
</script>

{#snippet cell(r: RuleRow, c: Column<RuleRow>)}
  {#if c.id === 'description'}
    <span class="desc">
      {#if compact}<a href={href(r)}>{r.description}</a>{:else}<span class="name">{r.description}</span>{/if}
      <span class="id">{r.id}</span>
    </span>
  {:else if c.id === 'mode'}
    <RuleModeControl ruleId={r.id} label="Mode of {r.description}" mode={r.mode} source={r.source} managed={r.managed} stored={r.stored}
      busy={busy.includes(r.id)} onchange={(m) => onmodechange?.(r, m)} onreset={() => onmodereset?.(r)} />
  {:else if c.id === 'last'}
    {#if r.lastRun}
      <span class="last"><a href="#/activity/automation/runs/{r.lastRun.id}"><Timestamp value={r.lastRun.startedAt} now={nowDate} /></a>
        <ClassificationCounts counts={r.lastRun.counts} compact /></span>
    {:else}<span class="muted">Not run yet</span>{/if}
  {:else if c.id === 'next'}
    {#if r.trigger}<span class="muted">Runs {r.trigger}</span>
    {:else if r.nextRun !== undefined}<Countdown to={r.nextRun} action="Runs" {now} expiredLabel="running soon" />
    {:else}<span class="muted">Paused</span>{/if}
  {:else if c.id === 'run'}
    {#if r.runNow.available}
      <Button size="sm" icon="play" onclick={() => onrun?.(r)}>Run now</Button>
    {:else}
      <Tooltip text={r.runNow.reason ?? 'Not available'}>
        {#snippet children(trigger)}<Button size="sm" icon="play" class="off" aria-disabled="true" {...trigger}>Run now</Button>{/snippet}
      </Tooltip>
    {/if}
  {:else}{c.value?.(r)}{/if}
{/snippet}

{#snippet runsOf(r: RuleRow)}
  <div class="runs">
    <Timeline entries={runEntries(runs[r.id] ?? [])} label="Recent runs of {r.description}" loading={runs[r.id] === undefined}
      emptyTitle="This rule has not run yet" limit={10} now={nowDate} />
  </div>
{/snippet}

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="rt" {onkeydown}>
  <DataTable rows={rules} {columns} rowKey={(r) => r.id} {cell} label="Automation rules" noun="rule" mode="auto" {loading} {error} {onretry}
    expand={compact ? undefined : runsOf} {expanded} {onexpandchange} />
</div>

<style>
  .desc { display: grid; min-width: 0; }
  .name, .desc a { color: var(--ink); font-weight: var(--weight-medium); overflow-wrap: anywhere; }
  .id { color: var(--ink-muted); font-family: var(--font-mono); font-size: var(--text-xs); }
  .last { display: grid; gap: var(--space-1); }
  .last a { color: inherit; }
  .muted { color: var(--ink-muted); font-size: var(--text-sm); }
  :global(.btn.off) { opacity: 0.55; cursor: not-allowed; }
  .runs { padding: var(--space-2) var(--space-4); }
</style>
