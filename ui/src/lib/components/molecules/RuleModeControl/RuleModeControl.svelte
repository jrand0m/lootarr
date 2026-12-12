<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  RuleModeControl: a rule's mode (Off, Dry run, Live) and where it comes from. A mode set
  here offers "Back to default"; when the config sets it the control is locked and the lock
  names the key and the source on hover; a mode stored here that the config overrides says so.
-->
<script lang="ts" module>
  import type { ManagedSource } from '../../atoms/ManagedValue/ManagedValue.svelte';

  export type RuleMode = 'off' | 'dry-run' | 'live';
  export type ModeSource = 'config' | 'stored' | 'stored-all' | 'default';
  export interface StoredMode { mode: string; used: boolean }
  export type { ManagedSource };
</script>

<script lang="ts">
  import { untrack } from 'svelte';
  import SegmentedControl from '../SegmentedControl/SegmentedControl.svelte';
  import StatusBadge from '../../atoms/StatusBadge/StatusBadge.svelte';
  import ManagedValue from '../../atoms/ManagedValue/ManagedValue.svelte';
  import Button from '../../atoms/Button/Button.svelte';
  import { lookupStatus } from '../../../status/vocabulary';

  interface Props {
    ruleId: string;
    mode: string;
    source: ModeSource | string;
    /** Where the config sets the mode (source config). */
    managed?: ManagedSource;
    stored?: StoredMode;
    /** A change is being saved. */
    busy?: boolean;
    /** Accessible name of the control; defaults to the rule id. */
    label?: string;
    onchange?: (mode: RuleMode) => void;
    onreset?: () => void;
  }
  let { ruleId, mode, source, managed, stored, busy = false, label, onchange, onreset }: Props = $props();

  const locked = $derived(source === 'config' || busy);
  const options = $derived((['off', 'dry-run', 'live'] as const).map((value) => ({ value, label: lookupStatus('ruleMode', value)!.label, disabled: locked })));
  // The control shows the mode it is given: a change is a request, and the new mode shows once the
  // owner confirms it by passing it back.
  let shown = $state(untrack(() => mode));
  $effect.pre(() => { shown = mode; });
  function request(m: string) {
    shown = mode;
    onchange?.(m as RuleMode);
  }
  const storedLabel = $derived(stored ? lookupStatus('ruleMode', stored.mode)?.label ?? stored.mode : '');
</script>

<div class="rmc" aria-busy={busy}>
  <SegmentedControl {options} bind:value={shown} size="sm" label={label ?? `Mode of ${ruleId}`} onchange={request} />
  <div class="source">
    {#if source === 'config' && managed}
      <ManagedValue managed={managed} value="Managed by config" />
    {:else}
      <StatusBadge family="modeSource" value={source} size="sm" appearance="plain" />
    {/if}
    {#if source === 'stored'}
      <Button size="sm" variant="ghost" onclick={() => onreset?.()} disabled={busy}>Back to default</Button>
    {/if}
  </div>
  {#if stored && !stored.used}
    <p class="unused">Stored mode {storedLabel} is not used: the config wins</p>
  {/if}
</div>

<style>
  .rmc { display: grid; gap: var(--space-1); justify-items: start; }
  .source { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .unused { margin: 0; color: var(--ink-muted); font-size: var(--text-sm); }
</style>
