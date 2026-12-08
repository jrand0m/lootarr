<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Profile-provider notices above the Profiles and Custom formats lists: "<plugin> has N changes
  waiting" with a link to review and apply them, and, while nothing custom exists yet, the offer to
  set up quality for the devices the owner watches on.
-->
<script lang="ts">
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import type { ProviderOffer, ProviderView } from '../../api/types';

  interface Props {
    providers?: ProviderView[];
    offer?: ProviderOffer;
    /** Nothing custom yet: show the setup offer. */
    empty?: boolean;
  }
  let { providers = [], offer, empty = false }: Props = $props();
  const waiting = $derived(providers.filter((p) => p.state === 'changesWaiting' && p.waiting > 0));
  const failing = $derived(providers.filter((p) => p.state === 'error'));
</script>

{#each waiting as p (p.id)}
  <Banner tone="info" icon="refresh" title="{p.name} has {p.waiting} {p.waiting === 1 ? 'change' : 'changes'} waiting">
    A plugin or lootarr update changed what it would create. Nothing changes until you apply it.
    {#snippet actions()}<Button size="sm" href="#/settings/plugins/modules/{encodeURIComponent(p.id)}">Review and apply</Button>{/snippet}
  </Banner>
{/each}
{#each failing as p (p.id)}
  <Banner tone="warn" icon="alert-triangle" title="{p.name} could not update its profiles">{p.error ?? ''}</Banner>
{/each}
{#if empty && offer?.showOnEmpty}
  <EmptyState icon="sliders" title="Set up quality for the devices you watch on" size="sm">
    Pick your devices and how big files should be; lootarr creates profiles that only grab files they play directly.
    {#snippet actions()}<Button variant="primary" href="#/settings/profiles/setup">Set up</Button>{/snippet}
  </EmptyState>
{/if}
