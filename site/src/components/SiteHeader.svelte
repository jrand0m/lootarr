<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import ThemeToggle from './ThemeToggle.svelte';
  import { href } from '../lib/paths';
  import { repo } from '../lib/samples';

  let { current }: { current: string } = $props();
  const links = [
    { path: '/docs/install/', label: 'Install' },
    { path: '/docs/first-run/', label: 'Docs' },
  ];
  const isCurrent = (p: string) => (p === '/docs/install/' ? current === p : current.startsWith('/docs/') && current !== '/docs/install/');
</script>

<header class="site-header">
  <div class="wrap bar">
    <a class="mark" href={href('/')} aria-label="lootarr home">
      <span class="glyph" aria-hidden="true"><i></i><i></i><i></i><i></i></span>lootarr
    </a>
    <nav aria-label="Site">
      {#each links as l (l.path)}
        <a href={href(l.path)} aria-current={isCurrent(l.path) ? 'page' : undefined}>{l.label}</a>
      {/each}
      <a href={repo}>GitHub</a>
    </nav>
    <ThemeToggle />
  </div>
</header>

<style>
  .site-header { background: var(--shell-bg); color: var(--shell-ink); border-bottom: var(--border-w) solid var(--shell-line); }
  .bar { display: flex; align-items: center; gap: var(--space-4); min-height: 3.5rem; }
  .mark { display: inline-flex; align-items: center; gap: var(--space-2); font-size: var(--text-lg); font-weight: var(--weight-semibold); color: var(--shell-ink); text-decoration: none; letter-spacing: -0.01em; }
  .glyph { display: grid; grid-template-columns: repeat(2, 0.4375rem); gap: 2px; }
  .glyph i { width: 0.4375rem; height: 0.4375rem; border: 1.5px solid currentColor; border-radius: 1px; }
  .glyph i:nth-child(1), .glyph i:nth-child(4) { background: currentColor; }
  nav { display: flex; gap: var(--space-1); margin-left: auto; }
  nav a { display: inline-flex; align-items: center; min-height: var(--target-min); padding: 0 var(--space-2); font-size: var(--text-md); font-weight: var(--weight-medium); color: var(--shell-ink-muted); text-decoration: none; border-radius: var(--radius-md); }
  nav a:hover { color: var(--shell-ink); background: var(--shell-hover); }
  nav a[aria-current='page'] { color: var(--shell-ink); background: var(--shell-active); }
  .bar :global(.theme) { color: var(--shell-ink); }
  .bar :global(.theme:hover) { background: var(--shell-hover); }
  @media (width >= 48rem) { nav a { padding: 0 var(--space-3); } }
</style>
