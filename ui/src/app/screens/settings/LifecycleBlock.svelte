<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  A download client's torrent lifecycle: whether the client supports it and the settings in
  effect, with a read error and a placeholder while loading. Presentational: the page that shows
  the client loads its downloader view and passes the lifecycle in.
-->
<script lang="ts">
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import PropertyList from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import type { DownloaderLifecycle } from '../../api/types';
  import { lifecycleFacts } from '../../torrents';

  interface Props {
    /** The client's name, for the list label. */
    name: string;
    /** The downloader view has arrived (its lifecycle may still be absent: not supported). */
    loaded: boolean;
    lifecycle?: DownloaderLifecycle | null;
    error?: { message: string; label: string };
    onretry?: () => void;
  }
  let { name, loaded, lifecycle, error, onretry }: Props = $props();
</script>

<section class="block" aria-labelledby="sp-lifecycle">
  <h2 id="sp-lifecycle">Torrent lifecycle</h2>
  {#if loaded}
    <PropertyList label="Torrent lifecycle of {name}" items={lifecycleFacts(lifecycle)}>
      {#snippet value(p)}<Timestamp value={String(p.value)} />{/snippet}
    </PropertyList>
  {:else if error}
    <ErrorState size="sm" title="Couldn't read the client's torrent lifecycle" code={error.label} {onretry} level={3}>{error.message}</ErrorState>
  {:else}
    <Skeleton shape="block" height="8rem" />
  {/if}
</section>

<style>
  .block { display: grid; gap: var(--space-3); min-width: 0; }
</style>
