<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): the shipped Settings › Automation view with fixture rules and settings. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import Banner from '../lib/components/molecules/Banner/Banner.svelte';
  import AutomationView from '../app/screens/settings/AutomationView.svelte';
  import ManagedBanner from '../app/screens/settings/ManagedBanner.svelte';
  import { automationLeaves, managedRuleRows, ruleRows } from '../lib/storybook/automation-fixtures';

  interface Props { variant?: 'default' | 'managed' | 'locked' | 'loading' | 'error' | 'disconnected' }
  let { variant = 'default' }: Props = $props();
  const err = 'lootarr is not answering. Check that the server is running and reachable.';
</script>

{#snippet banner()}
  {#if variant === 'locked'}<ManagedBanner kind="file" path="/config/lootarr.yml" />{/if}
  {#if variant === 'disconnected'}
    <Banner preset="stale">Live updates stopped at 11:52; what shows here may have changed since. It refreshes when the connection is back.</Banner>
  {/if}
{/snippet}

<Shell path="/settings/automation">
  <AutomationView rules={variant === 'loading' || variant === 'error' ? [] : variant === 'managed' ? managedRuleRows : ruleRows}
    rulesLoading={variant === 'loading'} rulesError={variant === 'error' ? err : undefined} onrulesretry={() => {}}
    leaves={variant === 'loading' || variant === 'error' ? [] : automationLeaves} leavesLoading={variant === 'loading'} leavesError={variant === 'error' ? err : undefined}
    onleavesretry={() => {}} {banner} />
</Shell>
