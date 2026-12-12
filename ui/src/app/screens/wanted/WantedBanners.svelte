<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Wanted lists: the notices above a list (stale while live updates are paused, shadow mode of the kind). -->
<script lang="ts">
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import type { Connection } from '../../../lib/components/templates/AppShell/AppShell.svelte';
  import { formatTimeOfDay } from '../../../lib/format/time';

  interface Props {
    connection?: Connection;
    /** When the list was last read. */
    loadedAt?: Date;
    /** The kind runs in shadow mode ("Movies"). */
    shadow?: string;
  }
  let { connection = 'live', loadedAt, shadow }: Props = $props();
</script>

{#if connection !== 'live'}
  <Banner preset="stale">Showing the list from {loadedAt ? formatTimeOfDay(loadedAt) : 'earlier'}; live updates are paused.</Banner>
{/if}
{#if shadow}
  <Banner preset="shadow">{shadow} run in shadow mode: searches record what they would grab and send nothing to a download client.</Banner>
{/if}
