<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import Button from '../../../ui/src/lib/components/atoms/Button/Button.svelte';
  import { href } from '../lib/paths';
</script>

<div class="wrap nf">
  <h1>This page does not exist</h1>
  <p>The address may be mistyped, or the page has moved.</p>
  <div class="actions">
    <Button variant="primary" href={href('/')}>Go to the overview</Button>
    <Button href={href('/docs/install/')}>Install lootarr</Button>
  </div>
</div>

<style>
  .nf { display: grid; gap: var(--space-4); justify-items: start; padding-top: var(--space-16); }
  h1 { font-size: var(--text-headline); }
  .actions { display: flex; flex-wrap: wrap; gap: var(--space-2); }
</style>
