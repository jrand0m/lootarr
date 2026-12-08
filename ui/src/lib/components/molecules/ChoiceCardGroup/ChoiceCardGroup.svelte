<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  ChoiceCardGroup: pick several values as cards (a list<enum> setting in onboarding: "Which devices
  do you watch on?"). Options are grouped under their group labels; an exclusive option ("Any
  device") is chosen on its own. Each card is a native checkbox, so Tab and Space work as usual;
  arrow keys move between cards. With `max` the remaining cards are disabled once it is reached;
  the last chosen card cannot be cleared below `min`.

    <ChoiceCardGroup label="Devices" options={devices} bind:value min={1} />
-->
<script lang="ts">
  import Field, { type FieldStateProps } from '../Field/Field.svelte';
  import { formatCount } from '../../../format/quantity';
  import { groupChoices, toggleChoice, type ChoiceOption } from './choices';

  interface Props extends FieldStateProps {
    value?: string[];
    options: ChoiceOption[];
    min?: number;
    max?: number;
    onchange?: (value: string[]) => void;
  }
  let { value = $bindable([]), options, min = 0, max = 0, onchange, ...field }: Props = $props();
  const id = $props.id();
  let root = $state<HTMLElement>();

  const groups = $derived(groupChoices(options));
  const full = $derived(max > 0 && value.length >= max);

  function toggle(v: string, on: boolean, input: HTMLInputElement) {
    const next = toggleChoice(value, options, v, on, min, max);
    input.checked = next.includes(v);
    if (next !== value) {
      value = next;
      onchange?.(value);
    }
  }

  function move(e: KeyboardEvent) {
    const step = e.key === 'ArrowDown' || e.key === 'ArrowRight' ? 1 : e.key === 'ArrowUp' || e.key === 'ArrowLeft' ? -1 : 0;
    if (!step || !root) return;
    const inputs = [...root.querySelectorAll<HTMLInputElement>('input:not(:disabled)')];
    const at = inputs.indexOf(e.target as HTMLInputElement);
    if (at < 0) return;
    e.preventDefault();
    inputs[(at + step + inputs.length) % inputs.length].focus();
  }
</script>

<Field {...field} group>
  {#snippet trailing()}<span class="count num">{formatCount(value.length, options.length)} selected</span>{/snippet}
  {#snippet children(c)}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="ccg" bind:this={root} onkeydown={move} aria-invalid={c.invalid || undefined}>
      {#each groups as g, gi (g.group)}
        <div class="grp" role="group" aria-labelledby={g.group ? `${id}-g${gi}` : undefined}>
          {#if g.group}<p class="gl" id="{id}-g{gi}">{g.group}</p>{/if}
          <div class="cards">
            {#each g.options as o (o.value)}
              {@const on = value.includes(o.value)}
              <label class="card" class:on class:off={c.disabled || c.readonly || o.disabled || (full && !on)}>
                <input
                  type="checkbox" checked={on} disabled={c.disabled || c.readonly || o.disabled || (full && !on)}
                  aria-describedby={o.description ? `${id}-${o.value}-d` : undefined}
                  onchange={(e) => toggle(o.value, e.currentTarget.checked, e.currentTarget)}
                />
                <span class="text">
                  <span class="label">{o.label}</span>
                  {#if o.description}<span class="desc" id="{id}-{o.value}-d">{o.description}</span>{/if}
                </span>
              </label>
            {/each}
          </div>
        </div>
      {/each}
    </div>
  {/snippet}
</Field>

<style>
  .count { color: var(--ink-muted); font-size: var(--text-sm); }
  .ccg { display: grid; gap: var(--space-4); }
  .grp { display: grid; gap: var(--space-2); }
  .gl { margin: 0; font-size: var(--text-sm); font-weight: var(--weight-medium); color: var(--ink-muted); }
  .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(13rem, 1fr)); gap: var(--space-2); }
  .card {
    display: flex; align-items: flex-start; gap: var(--space-2); padding: var(--space-3); min-height: var(--target-min);
    border: 1px solid var(--line); border-radius: var(--radius-md); background: var(--surface-raised); cursor: pointer;
  }
  .card:hover { border-color: var(--line-strong); }
  .card.on { border-color: var(--accent); background: var(--surface-selected); }
  .card.off { cursor: not-allowed; color: var(--ink-disabled); }
  .card:focus-within { outline: var(--focus-w) solid var(--focus-ring); outline-offset: var(--focus-offset); }
  .card input { margin-top: 0.1875rem; accent-color: var(--accent); }
  .text { display: grid; gap: var(--space-0-5); }
  .label { font-size: var(--text-md); color: inherit; }
  .desc { font-size: var(--text-sm); color: var(--ink-muted); }
  @media (width < 48rem) {
    .cards { grid-template-columns: 1fr; }
  }
</style>
