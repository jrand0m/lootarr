<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import SiteHeader from './components/SiteHeader.svelte';
  import SiteFooter from './components/SiteFooter.svelte';
  import DocsLayout from './components/DocsLayout.svelte';
  import { routeFor } from './routes';

  import type { Component } from 'svelte';

  let { path, page: Page }: { path: string; page: Component } = $props();
  const route = $derived(routeFor(path));
</script>

<svelte:head>
  <title>{route.docs ? `${route.title} · lootarr` : route.title}</title>
  <meta name="description" content={route.description} />
  <meta property="og:title" content={route.title} />
  <meta property="og:description" content={route.description} />
  <meta property="og:type" content="website" />
</svelte:head>

<a class="skip" href="#main">Skip to content</a>
<SiteHeader current={route.path} />
<main id="main" tabindex="-1">
  {#if route.docs}
    <DocsLayout {route}><Page /></DocsLayout>
  {:else}
    <Page />
  {/if}
</main>
<SiteFooter />

<style>
  .skip { position: absolute; left: var(--space-3); top: -4rem; z-index: 10; padding: var(--space-2) var(--space-3); background: var(--surface-overlay); border-radius: var(--radius-md); }
  .skip:focus-visible { top: var(--space-3); }
  main:focus { outline: none; }
</style>
