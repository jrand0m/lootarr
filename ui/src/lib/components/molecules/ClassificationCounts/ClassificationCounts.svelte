<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  ClassificationCounts: what a rule run found, as one compact row of badges ("5 acted",
  "1 deferred"). Zero counts are left out; a run that found nothing says so. Each count can
  link to the matching actions.
-->
<script lang="ts" module>
  /** The order counts read in: what happened first, then what is left. */
  export const classificationOrder = ['acted', 'would-act', 'deferred', 'ambiguous'] as const;
</script>

<script lang="ts">
  import StatusBadge from '../../atoms/StatusBadge/StatusBadge.svelte';
  import { lookupStatus } from '../../../status/vocabulary';

  interface Props {
    /** Count per classification; missing and zero counts are not shown. */
    counts: Partial<Record<string, number>>;
    /** Link of one classification's actions. */
    href?: (classification: string) => string;
    /** Small plain badges for table cells. */
    compact?: boolean;
  }
  let { counts, href, compact = false }: Props = $props();

  const shown = $derived(
    classificationOrder
      .filter((c) => (counts[c] ?? 0) > 0)
      .map((c) => ({ c, label: `${counts[c]} ${lookupStatus('classification', c)!.label.toLowerCase()}` })),
  );
</script>

{#if shown.length}
  <ul class={['counts', compact && 'compact']}>
    {#each shown as s (s.c)}
      <li>
        {#if href}
          <a href={href(s.c)}><StatusBadge family="classification" value={s.c} label={s.label} size="sm" appearance={compact ? 'plain' : 'tint'} /></a>
        {:else}
          <StatusBadge family="classification" value={s.c} label={s.label} size="sm" appearance={compact ? 'plain' : 'tint'} />
        {/if}
      </li>
    {/each}
  </ul>
{:else}
  <span class="none">Nothing found</span>
{/if}

<style>
  .counts { display: flex; flex-wrap: wrap; gap: var(--space-1); margin: 0; padding: 0; list-style: none; }
  .compact { gap: var(--space-0-5); }
  a { text-decoration: none; border-radius: var(--radius-sm); }
  a:hover { text-decoration: underline; }
  .none { color: var(--ink-muted); font-size: var(--text-sm); }
</style>
