<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- System › About: the running build and where it came from, the same fields as `lootarr version --json`, and the last restore. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import Link from '../../../lib/components/atoms/Link/Link.svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import PropertyList from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import { app } from '../../context.svelte';
  import { buildProperties } from '../../build';
  import { Resource } from '../../resource.svelte';
  import type { RestoreRecord } from '../../api/types';
  import { restorePath, restoredItems } from '../../backups';

  const { api, status } = app();
  const restore = new Resource((s) => api.get<RestoreRecord>(restorePath, undefined, s));
  onMount(() => {
    if (!status.data) void status.load();
    void restore.load();
  });
  const restored = $derived(restoredItems(restore.data));
  const items = $derived(status.data ? buildProperties(status.data.build ?? { version: status.data.version }) : []);
</script>

<h1 class="title">About</h1>
<p class="lede">lootarr manages TV, movies, music and books from one small binary.</p>

<section aria-labelledby="about-build">
  <h2 id="about-build">This build</h2>
  {#if status.error && !status.data}
    <ErrorState title="Couldn't load the build details" code={status.error.label} onretry={status.retry} level={3} />
  {:else if !status.data}
    <Skeleton shape="block" height="10rem" />
  {:else}
    <PropertyList label="Build details" {items} />
  {/if}
  <p class="note">
    Every release can be rebuilt from its tag and compared byte for byte with the published files.
    <Link external href="https://github.com/jrand0m/lootarr/blob/master/VERIFYING.md">How to verify a release</Link>
  </p>
</section>

{#if restored.length}
  <section aria-labelledby="about-restore">
    <h2 id="about-restore">Last restore</h2>
    <PropertyList label="Last restore" items={restored} />
  </section>
{/if}

<style>
  .title { font-size: var(--text-xl); margin-bottom: var(--space-2); }
  .lede { color: var(--ink-muted); margin-bottom: var(--space-6); }
  h2 { font-size: var(--text-lg); margin-bottom: var(--space-3); }
  section { max-width: 48rem; }
  section + section { margin-top: var(--space-6); }
  .note { margin-top: var(--space-4); font-size: var(--text-sm); color: var(--ink-muted); }
</style>
