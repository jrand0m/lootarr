<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Settings › Automation as it looks: every rule with its mode (editable unless the config sets
  it; each row opens what the rule did), then the automation settings as the config sets them,
  with the lock where it does.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import SettingsPage from '../../../lib/components/templates/SettingsPage/SettingsPage.svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import PropertyList, { type Property } from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import RuleTable, { type RuleRow } from '../../../lib/components/organisms/RuleTable/RuleTable.svelte';
  import type { RuleMode } from '../../../lib/components/molecules/RuleModeControl/RuleModeControl.svelte';
  import { leafProperty, type Leaf } from '../../automation';
  import { settingsSections } from './sections';

  interface Props {
    rules: RuleRow[];
    rulesLoading?: boolean;
    rulesError?: string;
    onrulesretry?: () => void;
    busy?: string[];
    onmodechange?: (rule: RuleRow, mode: RuleMode) => void;
    onmodereset?: (rule: RuleRow) => void;
    leaves?: Leaf[];
    leavesLoading?: boolean;
    leavesError?: string;
    onleavesretry?: () => void;
    banner?: Snippet;
  }
  let { rules, rulesLoading = false, rulesError, onrulesretry, busy = [], onmodechange, onmodereset, leaves = [], leavesLoading = false, leavesError, onleavesretry, banner }: Props = $props();
  const items = $derived(leaves.map(leafProperty));
  const docOf = (p: Property) => (p as Property & { doc?: string }).doc;
</script>

<SettingsPage sections={settingsSections()} current="automation" title="Automation" {banner}
  description="Rules that tidy up on their own, and the settings that steer automation. Each rule's actions are on Activity › Automation.">
  <section class="block" aria-labelledby="sa-rules">
    <h2 id="sa-rules">Rules</h2>
    <RuleTable compact rules={rules} loading={rulesLoading} error={rulesError} onretry={onrulesretry} {busy} {onmodechange} {onmodereset} />
  </section>

  <section class="block" aria-labelledby="sa-settings">
    <h2 id="sa-settings">Settings</h2>
    <p class="hint">Thresholds and limits are set in the config; a lock shows where the config file, an argument or a variable sets one.</p>
    {#if leavesLoading && !leaves.length}
      <Skeleton shape="block" height="8rem" />
    {:else if leavesError}
      <ErrorState size="sm" title="Couldn’t read the automation settings" onretry={onleavesretry} level={3}>{leavesError}</ErrorState>
    {:else}
      <PropertyList {items} label="Automation settings">
        {#snippet value(p)}
          <span class="leaf"><span class="v">{p.value === '' ? '—' : p.value}</span>{#if docOf(p)}<span class="doc">{docOf(p)}</span>{/if}</span>
        {/snippet}
      </PropertyList>
    {/if}
  </section>
</SettingsPage>

<style>
  .block { display: grid; gap: var(--space-3); }
  h2 { font-size: var(--text-lg); }
  .hint, .doc { color: var(--ink-muted); font-size: var(--text-sm); }
  .leaf { display: grid; gap: var(--space-0-5); min-width: 0; }
  .v { font-family: var(--font-mono); font-size: var(--text-sm); overflow-wrap: anywhere; }
</style>
