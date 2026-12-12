<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  QualityStep: the quality and format score an item has and the cutoff it works towards,
  "HDTV-720p · 0 → WEBDL-1080p · 0". Scores show only when either is set. The arrow is
  decorative; the accessible name reads "HDTV-720p, working towards WEBDL-1080p".
-->
<script lang="ts" module>
  export interface QualityAt {
    /** Display name from the quality list. */
    quality: string;
    score: number;
  }

  /** The accessible name: "HDTV-720p, score 0, working towards WEBDL-1080p, score 100". */
  export function qualityStepName(current: QualityAt, cutoff: QualityAt): string {
    const scored = current.score !== 0 || cutoff.score !== 0;
    const one = (q: QualityAt) => (scored ? `${q.quality}, score ${q.score}` : q.quality);
    return `${one(current)}, working towards ${one(cutoff)}`;
  }
</script>

<script lang="ts">
  interface Props {
    current: QualityAt;
    cutoff: QualityAt;
    size?: 'sm' | 'md';
  }
  let { current, cutoff, size = 'md' }: Props = $props();
  const scored = $derived(current.score !== 0 || cutoff.score !== 0);
</script>

{#snippet at(q: QualityAt)}
  <span class="q">{q.quality}</span>{#if scored}<span class="score num">· {q.score}</span>{/if}
{/snippet}

<span class="step {size}" role="img" aria-label={qualityStepName(current, cutoff)}>
  <span class="now" aria-hidden="true">{@render at(current)}</span>
  <span class="arrow" aria-hidden="true">→</span>
  <span class="goal" aria-hidden="true">{@render at(cutoff)}</span>
</span>

<style>
  .step { display: inline-flex; align-items: baseline; flex-wrap: wrap; gap: var(--space-1); min-width: 0; font-size: var(--text-sm); line-height: var(--leading-snug); }
  .step.sm { font-size: var(--text-xs); }
  .now, .goal { display: inline-flex; align-items: baseline; gap: var(--space-1); min-width: 0; overflow-wrap: anywhere; }
  .now { color: var(--ink-muted); }
  .goal { color: var(--ink); font-weight: var(--weight-medium); }
  .arrow { color: var(--ink-subtle); }
  .score { color: var(--ink-muted); font-weight: var(--weight-regular); }
</style>
