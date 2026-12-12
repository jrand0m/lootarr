<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  SourceProgressStrip: a search or migration fanned out over many indexers or sources.
  A segmented strip shows each source's state at a glance (pattern + tone, never colour
  alone); the list below names each one with its result count, time, skip reason or error.
  Progress counts answered sources; the summary is announced once, when all have answered.
  Sources that ended without an answer are counted by state: failed, timed out, queued, skipped.
  A queued source's wait names its day when that is not today; a skipped source with `until`
  says when it may be asked again.
  `own` counts results added by the caller itself, from no source (a migration's lootarr
  settings): they join the total, named by `ownLabel`, so it matches the list it summarises.
  A source that answered from results stored earlier says when they were stored; `onrefresh`
  then offers to ask every source anew.
-->
<script lang="ts" module>
  export interface SourceProgress {
    id: string;
    name: string;
    state: 'pending' | 'running' | 'queued' | 'ok' | 'skipped' | 'failed' | 'timeout';
    count?: number;
    /** Milliseconds to answer. */
    ms?: number;
    /** Skip reason or error message. */
    reason?: string;
    /** When a queued source's rate-limit slot opens, or a skipped one may be asked again (ISO time). */
    until?: string;
    /** Word before a skipped source's `until`: "resets"; default "until". */
    untilLabel?: string;
    /** The source has ended (a queued one was not asked). */
    final?: boolean;
    /** The answer came from results stored at this time (ISO); the source was not asked. */
    cachedAt?: string;
  }
</script>

<script lang="ts">
  import Button from '../../atoms/Button/Button.svelte';
  import StatusBadge from '../../atoms/StatusBadge/StatusBadge.svelte';
  import { formatCount } from '../../../format/quantity';
  import { formatRelative, formatUntil } from '../../../format/time';

  interface Props {
    sources: SourceProgress[];
    label?: string;
    /** Noun for counts: "results", "objects". */
    unit?: string;
    /** Singular of `unit`; default drops a trailing "s". */
    unitOne?: string;
    /** Show only the strip and summary (collapsed list). */
    compact?: boolean;
    /** Results from no source, added to the total. */
    own?: number;
    /** Who added the `own` results: "lootarr". */
    ownLabel?: string;
    /** Asks every source anew; offered when an answer came from stored results. */
    onrefresh?: () => void;
    /** Fixed "now" (ms) for stories and tests. */
    now?: number;
  }
  let { sources, label = 'Sources', unit = 'results', unitOne, compact = false, own = 0, ownLabel = 'lootarr', onrefresh, now }: Props = $props();
  const stored = $derived(sources.filter((s) => s.cachedAt).length);
  const age = (at: string) => formatRelative(new Date(at), new Date(now ?? Date.now()));
  const noun = (n: number) => (n === 1 ? (unitOne ?? unit.replace(/s$/, '')) : unit);

  const open = (s: SourceProgress) => s.state === 'pending' || s.state === 'running' || (s.state === 'queued' && !s.final);
  const finished = $derived(sources.filter((s) => !open(s)).length);
  const total = $derived(sources.reduce((a, s) => a + (s.count ?? 0), own));
  const ownNote = $derived(own ? ` (${formatCount(own)} from ${ownLabel})` : '');
  // Sources that ended without an answer, each state counted apart: "1 failed", "4 queued".
  const ended = (state: SourceProgress['state']) => sources.filter((s) => s.state === state && !open(s)).length;
  const unanswered = $derived(([['failed', 'failed'], ['timeout', 'timed out'], ['queued', 'queued'], ['skipped', 'skipped']] as const)
    .map(([state, word]) => [ended(state), word] as const).filter(([n]) => n > 0).map(([n, word]) => `${formatCount(n)} ${word}`));
  const tail = $derived(unanswered.map((u) => `, ${u}`).join(''));
  const done = $derived(finished === sources.length);
  const ms = (v: number) => (v < 1000 ? `${Math.round(v)} ms` : `${(v / 1000).toFixed(1)} s`);
</script>

<section class="sps" aria-label={label}>
  <div class="head">
    <span class="sum num">{formatCount(finished, sources.length)} answered · {formatCount(total)} {noun(total)}{ownNote}{unanswered.map((u) => ` · ${u}`).join('')}</span>
    {#if stored && onrefresh && done}<Button size="sm" icon="refresh" onclick={onrefresh}>Search the indexers again</Button>{/if}
    <span class="visually-hidden" role="status">{done ? `All ${sources.length} ${label.toLowerCase()} answered: ${formatCount(total)} ${noun(total)}${ownNote}${tail}` : ''}</span>
  </div>
  <div class="strip" aria-hidden="true">
    {#each sources as s (s.id)}<span class={['seg', s.state]}></span>{/each}
  </div>
  {#if !compact}
    <ul>
      {#each sources as s (s.id)}
        <li class={s.state}>
          <span class="name">{s.name}</span>
          <StatusBadge family="source" value={s.state} size="sm" appearance="plain" />
          <span class="facts num">
            {#if s.state === 'ok'}{formatCount(s.count ?? 0)} {noun(s.count ?? 0)}{#if s.ms !== undefined}{` · ${ms(s.ms)}`}{/if}{/if}
            {#if s.state === 'queued' && s.until}<span>until {formatUntil(new Date(s.until), new Date(now ?? Date.now()))}</span>{/if}
            {#if s.cachedAt}<span class="stored">stored {age(s.cachedAt)}</span>{/if}
            {#if s.reason}<span class="reason">{s.reason}</span>{/if}
            {#if s.state === 'skipped' && s.until}<span>{s.untilLabel ?? 'until'} {formatUntil(new Date(s.until), new Date(now ?? Date.now()))}</span>{/if}
          </span>
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .sps { display: grid; gap: var(--space-2); min-width: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-2); }
  .sum { font-size: var(--text-sm); color: var(--ink-muted); }
  .strip { display: flex; gap: var(--space-0-5); height: 0.625rem; }
  .seg { flex: 1; min-width: var(--space-1); border-radius: var(--radius-xs); background: var(--surface-sunken); border: var(--border-w) solid var(--line-strong); }
  .seg.ok { background: var(--tone-ok-solid); border-color: var(--tone-ok-solid); }
  .seg.failed { background: repeating-linear-gradient(135deg, var(--tone-error-solid) 0 2px, transparent 2px 4px); border-color: var(--tone-error-solid); }
  .seg.skipped { border-style: dashed; border-color: var(--tone-neutral-solid); background: none; }
  .seg.queued { border-style: dotted; border-color: var(--tone-info-solid); background: none; }
  .seg.timeout { background: repeating-linear-gradient(135deg, var(--tone-warn-solid) 0 2px, transparent 2px 4px); border-color: var(--tone-warn-solid); }
  .seg.running { background: repeating-linear-gradient(45deg, var(--tone-info-solid) 0 2px, transparent 2px 4px); border-color: var(--tone-info-solid); }
  ul { display: grid; padding: 0; list-style: none; }
  li {
    display: grid;
    grid-template-columns: minmax(6rem, 12rem) 7rem minmax(0, 1fr);
    align-items: center;
    gap: var(--space-0-5) var(--space-3);
    min-height: var(--row-h-compact);
    padding-block: var(--space-1);
    border-bottom: var(--border-w) solid var(--line);
    font-size: var(--text-sm);
  }
  li:last-child { border-bottom: 0; }
  .name { font-weight: var(--weight-medium); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .facts { display: flex; flex-wrap: wrap; gap: var(--space-1) var(--space-2); color: var(--ink-muted); }
  .failed .reason { color: var(--tone-error-ink); }
  .timeout .reason { color: var(--tone-warn-ink); }
  @media (width < 48rem) {
    li { grid-template-columns: minmax(0, 1fr) auto; }
    .facts { grid-column: 1 / -1; }
  }
</style>
