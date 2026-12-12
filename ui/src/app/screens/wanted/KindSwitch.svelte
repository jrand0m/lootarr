<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Wanted lists: links between the movie, TV and music screens of one list (plain links, so focus and history behave). -->
<script lang="ts">
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import type { WantedKind } from '../../api/types';
  import { wantedPath, type WantedReason } from '../../wanted';

  interface Props {
    current: WantedKind;
    /** The list the links stay in. */
    reason?: WantedReason;
    /** The enabled kinds; the switch shows when there is more than one. */
    kinds?: WantedKind[];
  }
  let { current, reason = 'missing', kinds = ['movie', 'tv', 'music'] }: Props = $props();
  const all: { kind: WantedKind; label: string; icon: 'film' | 'tv' | 'music' }[] = [
    { kind: 'movie', label: 'Movies', icon: 'film' }, { kind: 'tv', label: 'TV', icon: 'tv' }, { kind: 'music', label: 'Music', icon: 'music' },
  ];
  const shown = $derived(all.filter((k) => kinds.includes(k.kind)));
</script>

{#if shown.length > 1}
  <nav class="kinds" aria-label="Media kind">
    {#each shown as k (k.kind)}
      <Button size="sm" icon={k.icon} variant={current === k.kind ? 'secondary' : 'ghost'} href="#{wantedPath(reason, k.kind)}"
        aria-current={current === k.kind ? 'page' : undefined}>{k.label}</Button>
    {/each}
  </nav>
{/if}

<style>
  .kinds { display: inline-flex; gap: var(--space-1); }
</style>
