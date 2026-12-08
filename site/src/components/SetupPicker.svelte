<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Quick setup: pick a platform, then a path within it. Without JavaScript every path is shown
  one after another; with it, one at a time, and the choice is kept in the address (#docker,
  #synology) so a link opens the same path.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import SegmentedControl from '../../../ui/src/lib/components/molecules/SegmentedControl/SegmentedControl.svelte';
  import Tabs from '../../../ui/src/lib/components/molecules/Tabs/Tabs.svelte';
  import Link from '../../../ui/src/lib/components/atoms/Link/Link.svelte';
  import SetupSteps from './SetupSteps.svelte';
  import { findVariant, targets } from '../lib/setup';
  import { source } from '../lib/samples';

  let { details = true, hash = true }: { details?: boolean; hash?: boolean } = $props();

  let enhanced = $state(false);
  let target = $state(targets[0].id);
  const chosen: Record<string, string> = $state(Object.fromEntries(targets.map((t) => [t.id, t.variants[0].id])));
  const current = $derived(targets.find((t) => t.id === target) ?? targets[0]);

  onMount(() => {
    const fromHash = () => {
      const id = location.hash.slice(1);
      const t = targets.find((x) => x.id === id);
      const v = findVariant(id);
      if (t) target = t.id;
      else if (v) { target = v.target.id; chosen[v.target.id] = v.variant.id; }
    };
    if (hash) fromHash();
    enhanced = true;
    if (!hash) return;
    addEventListener('hashchange', fromHash);
    return () => removeEventListener('hashchange', fromHash);
  });

  function remember(id: string) {
    if (hash) history.replaceState(null, '', `#${id}`);
  }
</script>

<div class="picker" class:enhanced>
  {#if enhanced}
    <SegmentedControl label="Platform" options={targets.map((t) => ({ value: t.id, label: t.label }))} bind:value={target}
      onchange={(id) => remember(id)} />
  {/if}
  {#each targets as t (t.id)}
    <section class="target" hidden={enhanced && t.id !== current.id} aria-label={enhanced ? undefined : t.label}>
      {#if !enhanced}<h3 class="target-name">{t.label}</h3>{/if}
      {#if t.variants.length > 1 && enhanced}
        <Tabs label="{t.label} setup" tabs={t.variants.map((v) => ({ id: v.id, label: v.label }))} bind:value={chosen[t.id]}
          onchange={(id) => remember(id)}>
          {#snippet children(id)}
            {@const v = t.variants.find((x) => x.id === id) ?? t.variants[0]}
            <div class="variant">
              <SetupSteps variant={v} {details} />
              <p class="sample"><Link href={source(v.sample)} external>Sample files: {v.sample}</Link></p>
            </div>
          {/snippet}
        </Tabs>
      {:else}
        {#each enhanced ? t.variants.slice(0, 1) : t.variants as v (v.id)}
          <div class="variant" id={enhanced ? undefined : v.id}>
            {#if t.variants.length > 1}<h4 class="variant-name">{v.label}</h4>{/if}
            <SetupSteps variant={v} {details} />
            <p class="sample"><Link href={source(v.sample)} external>Sample files: {v.sample}</Link></p>
          </div>
        {/each}
      {/if}
    </section>
  {/each}
</div>

<style>
  .picker { display: grid; gap: var(--space-6); min-width: 0; }
  .picker > :global(.seg) { justify-self: start; }
  @media (width < 48rem) { .picker > :global(.seg) { flex-wrap: wrap; } }
  .target { display: grid; gap: var(--space-6); min-width: 0; }
  .target[hidden] { display: none; }
  .picker:not(.enhanced) .target + .target { padding-top: var(--space-8); border-top: var(--border-w) solid var(--line); }
  .target-name { font-size: var(--text-xl); }
  .variant { display: grid; gap: var(--space-4); min-width: 0; }
  .variant-name { font-size: var(--text-lg); }
  .sample { font-size: var(--text-md); }
</style>
