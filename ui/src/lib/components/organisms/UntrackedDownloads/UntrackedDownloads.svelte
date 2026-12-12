<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  UntrackedDownloads: what the download clients hold that lootarr has no record of (added by
  another app or by hand), so nothing imports it. A collapsible section under the Queue: each
  download with its kind, client and category, why it is stuck, its state and size, and an
  "Assign…" button that hands it to the caller (which adopts it). Long lists page `pageSize` at a
  time and filter by name or category. Clients that could not be listed are named. One column
  on narrow containers.
-->
<script lang="ts">
  import Button from '../../atoms/Button/Button.svelte';
  import MediaKindIcon from '../../atoms/MediaKindIcon/MediaKindIcon.svelte';
  import Quantity from '../../atoms/Quantity/Quantity.svelte';
  import StatusBadge from '../../atoms/StatusBadge/StatusBadge.svelte';
  import TextInput from '../../atoms/TextInput/TextInput.svelte';
  import AttentionLine from '../../molecules/AttentionLine/AttentionLine.svelte';
  import type { Untracked } from '../../../assign/model';

  interface Props {
    items: Untracked[];
    /** Clients that could not be listed. */
    unreachable?: string[];
    onassign?: (u: Untracked) => void;
    /** Expanded. */
    open?: boolean;
    pageSize?: number;
  }
  let { items, unreachable = [], onassign, open = $bindable(false), pageSize = 20 }: Props = $props();

  let filter = $state('');
  let limit = $state(0);
  const size = $derived(limit || pageSize);
  const matching = $derived.by(() => {
    const f = filter.trim().toLowerCase();
    return f ? items.filter((u) => u.name.toLowerCase().includes(f) || (u.category ?? '').toLowerCase().includes(f)) : items;
  });
  const shown = $derived(matching.slice(0, size));
  const more = $derived(Math.min(pageSize, matching.length - shown.length));
  const count = $derived(`${items.length} ${items.length === 1 ? 'download' : 'downloads'}`);
</script>

{#if items.length || unreachable.length}
  <section class="untracked" aria-label="Not tracked by lootarr">
    <details bind:open>
      <summary>
        <span class="head">Not tracked by lootarr</span>
        <span class="count">{count} in your download client that nothing imports</span>
      </summary>
      {#if unreachable.length}<p class="note">Could not list {unreachable.join(', ')}.</p>{/if}
      {#if items.length > pageSize}
        <TextInput type="search" icon="search" bind:value={filter} placeholder="Filter by name or category" aria-label="Filter untracked downloads"
          oninput={() => (limit = 0)} />
      {/if}
      <ul>
        {#each shown as u (`${u.client}/${u.id}`)}
          <li>
            <span class="title">
              <MediaKindIcon kind={u.kind} />
              <span class="t">
                <span class="name" title={u.name}>{u.name}</span>
                <span class="sub">{u.client}{u.category ? ` · ${u.category}` : ''}</span>
                <AttentionLine attention={u.attention} title={u.name} />
              </span>
            </span>
            <span class="state">
              {#if u.state === 'seeding'}<StatusBadge family="download" value="completed" detail="seeding" size="sm" />
              {:else}<StatusBadge family="download" value={u.state} detail={u.state === 'downloading' ? `${Math.round(u.progress * 100)}%` : undefined} size="sm" />{/if}
            </span>
            <span class="size">{#if u.size}<Quantity kind="bytes" value={u.size} />{:else}—{/if}</span>
            <span class="act">{#if onassign && u.attention.assignable}<Button size="sm" icon="link" aria-label="Assign {u.name}" onclick={() => onassign(u)}>Assign…</Button>{/if}</span>
          </li>
        {:else}
          <li class="none">Nothing matches “{filter}”.</li>
        {/each}
      </ul>
      {#if more > 0}<Button size="sm" onclick={() => (limit = size + pageSize)}>Show {more} more</Button>{/if}
    </details>
  </section>
{/if}

<style>
  .untracked { container-type: inline-size; border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); background: var(--surface-raised); }
  details { display: grid; gap: var(--space-3); padding: var(--space-3) var(--space-4); }
  details[open] > :not(summary) { margin-block-start: var(--space-3); }
  summary { cursor: pointer; display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-1) var(--space-3); }
  .head { font-weight: var(--weight-semibold); }
  .count, .note, .sub, .none { color: var(--ink-muted); font-size: var(--text-sm); }
  ul { list-style: none; margin: 0; padding: 0; display: grid; }
  li { display: grid; grid-template-columns: minmax(0, 1fr) 11rem 5.5rem 6.5rem; align-items: center; gap: var(--space-3);
    padding-block: var(--space-2); border-block-start: var(--border-w) solid var(--line); }
  li.none { display: block; }
  .title { display: flex; gap: var(--space-2); align-items: flex-start; min-width: 0; }
  .t { display: grid; gap: 2px; min-width: 0; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: var(--weight-medium); }
  .size { text-align: end; font-variant-numeric: tabular-nums; }
  .act { justify-self: end; }
  @container (width < 40rem) {
    li { grid-template-columns: minmax(0, 1fr) auto; }
    .title { grid-column: 1 / -1; }
    .name { white-space: normal; overflow-wrap: anywhere; }
    .size { text-align: start; }
    .act { grid-column: 1 / -1; justify-self: start; }
  }
</style>
