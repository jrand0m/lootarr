<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Wanted › Calendar › Subscribe: the feed address with the read-only key, for a calendar app.
  Reads the read-only assistant key when opened; anyone holding the address can read the
  calendar until that key is rotated or revoked.
-->
<script lang="ts">
  import Dialog from '../../../lib/components/organisms/Dialog/Dialog.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import CopyableValue from '../../../lib/components/atoms/CopyableValue/CopyableValue.svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { feedUrl } from '../../calendar';

  let { open = $bindable(false), base }: { open?: boolean; base?: string } = $props();
  const { api } = app();
  const key = new Resource((s) => api.get<{ apiKey: string }>('auth/apikey/readonly', undefined, s));
  $effect(() => {
    if (open && !key.data) void key.load();
  });
  const url = $derived(key.data ? feedUrl(base ?? document.baseURI, key.data.apiKey) : '');
</script>

<Dialog bind:open title="Subscribe to the calendar" description="Add this address to a calendar app to see episodes and releases from a week ago to four weeks ahead.">
  {#if key.error}
    <ErrorState title="Couldn't read the read-only assistant key" code={key.error.label} onretry={key.retry} size="sm">{key.error.message}</ErrorState>
  {:else if !key.data}
    <Skeleton shape="text" width="100%" height="2.75rem" />
  {:else}
    <div class="body">
      <CopyableValue value={url} label="Calendar address" secret />
      <p>The address carries the read-only assistant key: anyone holding it can read this calendar and look things up the way an assistant can.</p>
      <p>To end every subscription, rotate or revoke that key in Settings › General.</p>
      <p>Apps refresh it on their own schedule, usually every few hours.</p>
    </div>
  {/if}
  {#snippet actions()}
    <Button href="#/settings/general" variant="ghost" onclick={() => (open = false)}>Manage the key</Button>
    <Button variant="primary" onclick={() => (open = false)}>Done</Button>
  {/snippet}
</Dialog>

<style>
  .body { display: grid; gap: var(--space-3); }
  p { color: var(--ink-muted); font-size: var(--text-sm); line-height: var(--leading-snug); }
</style>
