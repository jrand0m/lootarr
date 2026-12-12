<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Activity › Torrents, loaded on first visit as its own chunk; a skeleton holds the page meanwhile. -->
<script lang="ts">
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';

  const screen = import('./Torrents.svelte');
</script>

{#await screen}
  <div aria-busy="true" aria-label="Loading torrents"><Skeleton shape="block" height="20rem" /></div>
{:then m}
  <m.default />
{:catch}
  <ErrorState title="Couldn't open this screen" code="chunk" onretry={() => location.reload()} level={2}>This screen could not be loaded. Reload the page to fetch the current version.</ErrorState>
{/await}
