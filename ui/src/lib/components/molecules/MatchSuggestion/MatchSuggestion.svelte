<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  MatchSuggestion: the library item a file found in a root folder probably belongs to, with how
  sure lootarr is (the reasons are the badge's hint) and a warning when adopting it replaces the
  item's current file. "Change" opens an AsyncPicker in place to pick another item; Escape closes
  it and returns focus to "Change". Without a suggestion it reads "No match" and offers
  "Pick an item".
-->
<script lang="ts" module>
  import type { MediaKind } from '../../../tokens';
  export interface MatchCandidate {
    /** "Dockside (2026)", "The Long Haul · S02E03–E04", "Harbour Lights · Track 4". */
    label: string;
    href?: string;
    kind?: MediaKind;
    confidence: 'high' | 'medium' | 'low' | 'none';
    /** Why lootarr thinks so: "title and year match". */
    reasons?: string[];
    /** The item already has a file: adopting replaces it. */
    hasFile?: boolean;
  }
</script>

<script lang="ts">
  import Button from '../../atoms/Button/Button.svelte';
  import Icon from '../../atoms/Icon/Icon.svelte';
  import MediaKindIcon from '../../atoms/MediaKindIcon/MediaKindIcon.svelte';
  import StatusBadge from '../../atoms/StatusBadge/StatusBadge.svelte';
  import AsyncPicker, { type PickerOption, type PickerSearch } from '../AsyncPicker/AsyncPicker.svelte';
  import { tick } from 'svelte';

  interface Props {
    suggestion?: MatchCandidate;
    /** Other candidates beside this one. */
    alternatives?: number;
    /** The user picked this target by hand. */
    changed?: boolean;
    search: PickerSearch;
    readonly?: boolean;
    onchange?: (picked: PickerOption) => void;
  }
  let { suggestion, alternatives = 0, changed = false, search, readonly = false, onchange }: Props = $props();

  let picking = $state(false);
  let root = $state<HTMLElement>();
  const hint = $derived(suggestion?.reasons?.length ? suggestion.reasons.join('; ') : undefined);

  async function open() {
    picking = true;
    await tick();
    root?.querySelector<HTMLInputElement>('[role="combobox"]')?.focus();
  }
  async function close() {
    picking = false;
    await tick();
    root?.querySelector<HTMLButtonElement>('[data-change]')?.focus();
  }
  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && picking && !e.defaultPrevented) {
      e.preventDefault();
      void close();
    }
  }
  function picked(v: PickerOption[]) {
    if (!v[0]) return;
    onchange?.(v[0]);
    void close();
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="match" bind:this={root} {onkeydown}>
  {#if picking}
    <AsyncPicker {search} label="Item for this file" noun="items" placeholder="Find an item" onchange={picked} />
  {:else}
    <div class="line">
      {#if suggestion}
        {#if suggestion.kind}<MediaKindIcon kind={suggestion.kind} />{/if}
        {#if suggestion.href}<a class="label" href={suggestion.href}>{suggestion.label}</a>{:else}<span class="label">{suggestion.label}</span>{/if}
        <StatusBadge family="matchConfidence" value={suggestion.confidence} size="sm" {hint} />
        {#if alternatives > 0}<span class="more">+{alternatives} more</span>{/if}
      {:else}
        <StatusBadge family="matchConfidence" value="none" size="sm" />
      {/if}
      {#if !readonly}
        <Button size="sm" variant="ghost" data-change onclick={open}>{suggestion ? 'Change' : 'Pick an item'}</Button>
      {/if}
    </div>
    {#if suggestion?.hasFile || changed}
      <div class="notes">
        {#if suggestion?.hasFile}<span class="warn"><Icon name="swap" size="sm" />Replaces the current file</span>{/if}
        {#if changed}<span><Icon name="pencil" size="sm" />Picked by you</span>{/if}
      </div>
    {/if}
  {/if}
</div>

<style>
  .match { display: flex; flex-direction: column; gap: var(--space-0-5); min-width: 0; }
  .line { display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
  .label { color: var(--ink); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  a.label { text-decoration: none; }
  a.label:hover { text-decoration: underline; }
  .more { color: var(--ink-muted); font-size: var(--text-xs); white-space: nowrap; }
  .notes { display: flex; gap: var(--space-3); color: var(--ink-muted); font-size: var(--text-xs); }
  .notes span { display: inline-flex; align-items: center; gap: var(--space-1); }
</style>
