<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { docs, type Route } from '../routes';
  import { href } from '../lib/paths';

  let { route, children }: { route: Route; children: Snippet } = $props();
  const i = $derived(docs.findIndex((d) => d.path === route.path));
  const prev = $derived(docs[i - 1]);
  const next = $derived(docs[i + 1]);
</script>

<div class="wrap docs">
  <nav class="side" aria-label="Documentation">
    <p class="head">Documentation</p>
    <ul>
      {#each docs as d (d.path)}
        <li><a href={href(d.path)} aria-current={d.path === route.path ? 'page' : undefined}>{d.nav}</a></li>
      {/each}
    </ul>
  </nav>
  <article class="prose">
    <header class="page-head">
      <h1>{route.title}</h1>
      <p class="lead">{route.description}</p>
    </header>
    {@render children()}
    <nav class="pager" aria-label="Next and previous">
      {#if prev}<a class="prev" href={href(prev.path)}><span>Previous</span>{prev.nav}</a>{/if}
      {#if next}<a class="next" href={href(next.path)}><span>Next</span>{next.nav}</a>{/if}
    </nav>
  </article>
</div>

<style>
  .docs { display: grid; gap: var(--space-6); padding-top: var(--space-8); }
  @media (width >= 64rem) { .docs { grid-template-columns: 13rem minmax(0, 1fr); gap: var(--space-12); padding-top: var(--space-12); } }
  .side .head { margin-bottom: var(--space-2); font-size: var(--text-sm); font-weight: var(--weight-semibold); color: var(--ink-muted); }
  .side ul { display: flex; flex-wrap: wrap; gap: var(--space-1); padding: 0; list-style: none; }
  .side a { display: flex; align-items: center; min-height: var(--target-min); padding: 0 var(--space-3); font-size: var(--text-md); color: var(--ink-muted); text-decoration: none; border-radius: var(--radius-md); }
  .side a:hover { color: var(--ink); background: var(--surface-hover); }
  .side a[aria-current='page'] { color: var(--ink); font-weight: var(--weight-medium); background: var(--surface-selected); }
  @media (width < 64rem) { .side a { border: var(--border-w) solid var(--line); } }
  @media (width >= 64rem) {
    .side { position: sticky; top: var(--space-6); align-self: start; }
    .side ul { display: grid; gap: var(--space-0-5); }
    .side a { min-height: var(--control-h-md); }
  }
  .page-head { display: grid; gap: var(--space-3); padding-bottom: var(--space-2); }
  .page-head h1 { font-size: var(--text-headline); letter-spacing: -0.015em; }
  .pager { display: flex; flex-wrap: wrap; gap: var(--space-3); margin-top: var(--space-10); padding-top: var(--space-6); border-top: var(--border-w) solid var(--line); }
  .pager a { display: grid; gap: var(--space-0-5); padding: var(--space-3) var(--space-4); min-width: 12rem; font-weight: var(--weight-medium); text-decoration: none; border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); background: var(--surface-raised); }
  .pager a:hover { border-color: var(--line-strong); }
  .pager span { font-size: var(--text-sm); font-weight: var(--weight-regular); color: var(--ink-muted); }
  .pager .next { margin-left: auto; text-align: right; }
</style>
