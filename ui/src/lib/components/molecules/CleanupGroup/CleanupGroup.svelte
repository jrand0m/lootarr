<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  CleanupGroup: one group of a download client's torrents the cleanup can clear ("Imported and
  finished"). Counts and sizes as Quantities, a Meter of the removable share against the kept
  ones, "Review" to see the members and a primary "Remove N" that is off while nothing is
  removable. Torrents still being checked stay until their check ends; `busy` shows the removal
  running; `error` says why the last attempt failed. Both actions are plain buttons in reading
  order, so Tab reaches Review then Remove.
-->
<script lang="ts">
  import Button from '../../atoms/Button/Button.svelte';
  import Icon from '../../atoms/Icon/Icon.svelte';
  import Meter from '../../atoms/Meter/Meter.svelte';
  import Quantity from '../../atoms/Quantity/Quantity.svelte';
  import { formatCount } from '../../../format/quantity';

  interface Props {
    title: string;
    description?: string;
    /** Torrents in the group and their total size in bytes. */
    count: number;
    size: number;
    /** Torrents a confirmation removes and their size. */
    removable: number;
    removableSize: number;
    /** Torrents that stay (only copy, files not visible, still being checked). */
    kept: number;
    /** Members whose files are still being compared with the library. */
    checking?: number;
    /** The removal is running. */
    busy?: boolean;
    /** Why the last removal or load failed. */
    error?: string;
    /** Heading level inside the page outline. */
    level?: 2 | 3 | 4;
    onreview?: () => void;
    onconfirm?: () => void;
  }
  let { title, description, count, size, removable, removableSize, kept, checking = 0, busy = false, error, level = 3, onreview, onconfirm }: Props = $props();

  const id = $props.id();
  const torrents = (n: number) => (n === 1 ? 'torrent' : 'torrents');
</script>

<section class="cg" aria-labelledby="{id}-t" aria-busy={busy || undefined}>
  <div class="head">
    <svelte:element this={`h${level}`} id="{id}-t" class="title">{title}</svelte:element>
    {#if description}<p class="desc">{description}</p>{/if}
  </div>

  <dl class="nums">
    <div><dt>In the group</dt><dd><Quantity kind="count" value={count} /> {torrents(count)}<span class="sep" aria-hidden="true">·</span><Quantity kind="bytes" value={size} /></dd></div>
    <div><dt>Removable</dt><dd><Quantity kind="count" value={removable} /> {torrents(removable)}<span class="sep" aria-hidden="true">·</span><Quantity kind="bytes" value={removableSize} /></dd></div>
    <div><dt>Kept</dt><dd><Quantity kind="count" value={kept} /> {torrents(kept)}</dd></div>
  </dl>

  <Meter label="Removable in {title}" value={removable} max={Math.max(count, 1)} valueText="{formatCount(removable, count)} removable" />

  {#if checking}
    <p class="note"><Icon name="refresh" size="sm" />{formatCount(checking)} still being checked; they stay until the check ends.</p>
  {/if}
  {#if error}
    <p class="error" role="alert"><Icon name="alert-triangle" size="sm" />{error}</p>
  {/if}

  <div class="actions">
    <Button icon="list" onclick={onreview}>Review</Button>
    <Button variant="primary" icon="trash" disabled={removable === 0} loading={busy} onclick={onconfirm}>Remove {formatCount(removable)}</Button>
  </div>
</section>

<style>
  .cg {
    display: grid;
    gap: var(--space-3);
    padding: var(--space-4);
    background: var(--surface-raised);
    border: var(--border-w) solid var(--line);
    border-radius: var(--radius-lg);
    min-width: 0;
  }
  .head { display: grid; gap: var(--space-1); }
  .title { font-size: var(--text-lg); line-height: var(--leading-tight); }
  .desc { font-size: var(--text-sm); color: var(--ink-muted); max-width: var(--measure); }
  .nums { display: flex; flex-wrap: wrap; gap: var(--space-2) var(--space-6); margin: 0; }
  .nums div { display: grid; gap: var(--space-0-5); }
  dt { font-size: var(--text-xs); color: var(--ink-muted); font-weight: var(--weight-medium); }
  dd { margin: 0; font-size: var(--text-md); font-variant-numeric: tabular-nums; display: flex; align-items: baseline; gap: var(--space-1); }
  .sep { color: var(--ink-subtle); }
  .note, .error { display: flex; align-items: center; gap: var(--space-1-5); font-size: var(--text-sm); }
  .note { color: var(--ink-muted); }
  .error { color: var(--tone-error-ink); }
  .actions { display: flex; flex-wrap: wrap; gap: var(--space-2); justify-content: flex-end; }
</style>
