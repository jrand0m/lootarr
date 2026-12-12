<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  MatchCandidates: the library items a download can be linked to, as one radio group. Items
  the release name names carry a "Named by the release" tag; the rest came from a search. A
  picked series opens its episodes: one checkbox per season (mixed when some of its episodes
  are picked) and every episode in a disclosure, with a one-line summary ("S02 · 10
  episodes"). `allowNone` adds "Leave it unlinked" (re-file only). `value` is the picked
  candidate's key (`kind:id`, "" for none); `units` the picked episode ids of a series.
-->
<script lang="ts" module>
  import type { AssignCandidate, AssignRef } from '../../../assign/model';
  export const candidateKey = (c: AssignCandidate) => `${c.item.kind}:${c.item.id}`;
  /** The links a pick makes: a series' picked episodes, else the candidate's own links. */
  export function linksOf(c: AssignCandidate | undefined, units: number[]): AssignRef[] {
    if (!c) return [];
    if (!c.units) return c.links;
    const on = new Set(units);
    return c.units.filter((u) => on.has(u.item.id)).map((u) => u.item);
  }
</script>

<script lang="ts">
  import Radio from '../../atoms/Radio/Radio.svelte';
  import Checkbox from '../../atoms/Checkbox/Checkbox.svelte';
  import Chip from '../../atoms/Chip/Chip.svelte';
  import { episodeSummary, seasonsOf } from '../../../assign/model';

  interface Props {
    candidates: AssignCandidate[];
    value?: string;
    units?: number[];
    /** Offer "Leave it unlinked". */
    allowNone?: boolean;
    /** Accessible name of the group. */
    label?: string;
    onchange?: (value: string, units: number[]) => void;
  }
  let { candidates, value = $bindable(''), units = $bindable([]), allowNone = false, label = 'Library item', onchange }: Props = $props();
  const name = $props.id();

  const picked = $derived(candidates.find((c) => candidateKey(c) === value));
  const on = $derived(new Set(units));
  const seasons = $derived(picked?.units ? seasonsOf(picked.units) : []);

  function pick(c: AssignCandidate | undefined) {
    value = c ? candidateKey(c) : '';
    units = c?.units ? c.links.map((l) => l.id) : [];
    onchange?.(value, units);
  }
  function setUnits(ids: number[], checked: boolean) {
    const next = new Set(units);
    for (const id of ids) if (checked) next.add(id); else next.delete(id);
    units = picked?.units?.map((u) => u.item.id).filter((id) => next.has(id)) ?? [];
    onchange?.(value, units);
  }
  const all = (ids: number[]) => ids.every((id) => on.has(id));
  const some = (ids: number[]) => ids.some((id) => on.has(id));
  const detail = (c: AssignCandidate) => [c.subtitle, c.year ? String(c.year) : ''].filter(Boolean).join(' · ') || undefined;
</script>

<div class="mc" role="radiogroup" aria-label={label}>
  {#each candidates as c (candidateKey(c))}
    <div class="row" class:on={picked === c}>
      <div class="head">
        <Radio {name} value={candidateKey(c)} group={value} label={c.title} description={detail(c)} onchange={() => pick(c)} />
        {#if c.exact}<Chip label="Named by the release" />{/if}
      </div>
      {#if picked === c && c.units}
        <div class="eps">
          <p class="sum" aria-live="polite">{episodeSummary(c.units, on)}</p>
          <div class="seasons">
            {#each seasons as s (s.season)}
              {@const ids = s.units.map((u) => u.item.id)}
              <Checkbox label="Season {s.season}" description="{s.units.length} episodes" checked={all(ids)} indeterminate={!all(ids) && some(ids)}
                onchange={(e) => setUnits(ids, (e.currentTarget as HTMLInputElement).checked)} />
            {/each}
          </div>
          <details>
            <summary>Choose episodes</summary>
            <div class="grid">
              {#each c.units as u (u.item.id)}
                <Checkbox label={u.label} checked={on.has(u.item.id)} onchange={(e) => setUnits([u.item.id], (e.currentTarget as HTMLInputElement).checked)} />
              {/each}
            </div>
          </details>
        </div>
      {/if}
    </div>
  {/each}
  {#if allowNone}
    <div class="row" class:on={value === ''}>
      <Radio {name} value="" group={value} label="Leave it unlinked" description="Only file it under the kind's category" onchange={() => pick(undefined)} />
    </div>
  {/if}
</div>

<style>
  .mc { display: grid; gap: var(--space-2); min-width: 0; }
  .row { display: grid; gap: var(--space-2); padding: var(--space-2) var(--space-3); border: var(--border-w) solid var(--line); border-radius: var(--radius-md); min-width: 0; }
  .row.on { border-color: var(--accent); background: var(--accent-tint); }
  .head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-1) var(--space-2); min-width: 0; }
  .eps { display: grid; gap: var(--space-2); padding-inline-start: var(--space-6); }
  .sum { font-size: var(--text-sm); color: var(--ink-muted); }
  .seasons { display: flex; flex-wrap: wrap; gap: var(--space-2) var(--space-4); }
  summary { cursor: pointer; font-size: var(--text-sm); color: var(--accent-ink); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(12rem, 1fr)); gap: var(--space-1) var(--space-3); margin-top: var(--space-2); max-height: 16rem; overflow: auto; }
  @media (width < 48rem) { .eps { padding-inline-start: 0; } }
</style>
