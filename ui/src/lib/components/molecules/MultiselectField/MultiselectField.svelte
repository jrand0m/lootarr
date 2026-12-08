<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  MultiselectField (schema field: multiselect): several values from a list, as checkboxes in a fieldset.
  Shows "n of m selected" so the choice is countable at a glance. Options with a `group` are shown
  under their group label (first-appearance order); an `exclusive` option is chosen on its own.
  Lists longer than a screen belong in AsyncPicker with `multiple`.
-->
<script lang="ts">
  import Field, { type FieldStateProps } from '../Field/Field.svelte';
  import Checkbox from '../../atoms/Checkbox/Checkbox.svelte';
  import type { SelectOption } from '../../atoms/Select/Select.svelte';
  import { formatCount } from '../../../format/quantity';
  import { groupChoices, toggleChoice } from '../ChoiceCardGroup/choices';

  interface Props extends FieldStateProps {
    value?: string[];
    options: (SelectOption & { description?: string; group?: string; exclusive?: boolean })[];
    columns?: 1 | 2 | 3;
    onchange?: (value: string[]) => void;
  }
  let { value = $bindable([]), options, columns = 1, onchange, ...field }: Props = $props();
  const id = $props.id();
  const groups = $derived(groupChoices(options));

  function toggle(v: string, on: boolean, input: HTMLInputElement) {
    value = toggleChoice(value, options, v, on);
    input.checked = value.includes(v);
    onchange?.(value);
  }
</script>

<Field {...field} group>
  {#snippet trailing()}<span class="count num">{formatCount(value.length, options.length)} selected</span>{/snippet}
  {#snippet children(c)}
    {#each groups as g, gi (g.group)}
      <div class="grp" role={g.group ? 'group' : undefined} aria-labelledby={g.group ? `${id}-g${gi}` : undefined}>
        {#if g.group}<p class="gl" id="{id}-g{gi}">{g.group}</p>{/if}
        <div class="opts" style:--cols={columns} aria-invalid={c.invalid || undefined}>
          {#each g.options as o (o.value)}
            <Checkbox
              label={o.label} description={o.description} checked={value.includes(o.value)}
              disabled={c.disabled || c.readonly || o.disabled}
              onchange={(e) => toggle(o.value, (e.currentTarget as HTMLInputElement).checked, e.currentTarget as HTMLInputElement)}
            />
          {/each}
        </div>
      </div>
    {/each}
  {/snippet}
</Field>

<style>
  .count { color: var(--ink-muted); font-size: var(--text-sm); }
  .grp + .grp { margin-top: var(--space-3); }
  .gl { margin: 0 0 var(--space-1-5); font-size: var(--text-sm); font-weight: var(--weight-medium); color: var(--ink-muted); }
  .opts { display: grid; grid-template-columns: repeat(var(--cols), minmax(0, 1fr)); gap: var(--space-2) var(--space-4); }
  @media (width < 48rem) {
    .opts { grid-template-columns: 1fr; }
  }
  @media (width < 48rem), (pointer: coarse) {
    .opts { gap: 0; }
    .opts :global(.cb) { min-height: var(--target-min); align-items: center; }
  }
</style>
