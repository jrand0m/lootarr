<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Story helper (not a design-system component): renders the same content in the light and the
  dark theme side by side. Tokens are re-declared on any [data-theme] element (tokens.css), so
  each panel carries its own theme regardless of the toolbar. `label` names the panels when a
  page holds several pairs.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { children, label }: { children: Snippet; label?: string } = $props();

  const name = (theme: string) => (label ? `${label}, ${theme.toLowerCase()} theme` : `${theme} theme`);
</script>

<div class="pair">
  <section class="panel" data-theme="light" aria-label={name('Light')}>
    {@render children()}
  </section>
  <section class="panel" data-theme="dark" aria-label={name('Dark')}>
    {@render children()}
  </section>
</div>

<style>
  .pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr)); gap: var(--space-4); }
  .panel {
    background: var(--surface-ground);
    color: var(--ink);
    border: var(--border-w) solid var(--line);
    border-radius: var(--radius-lg);
    padding: var(--space-6);
    display: grid;
    gap: var(--space-5);
    align-content: start;
  }
</style>
