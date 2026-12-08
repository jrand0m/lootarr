<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ThemePair from '../storybook/ThemePair.svelte';
  import Icon from '../components/atoms/Icon/Icon.svelte';
  import { iconNames } from '../components/atoms/Icon/icons';

  const { Story } = defineMeta({ title: 'Foundations/Icons', tags: ['autodocs'] });
</script>

<Story name="Set" asChild>
  <ThemePair>
    <p style="font-size: var(--text-sm); color: var(--ink-muted)">{iconNames.length} authored icons · 24 px grid · 1.75 stroke · round caps and joins · currentColor.</p>
    <div style="display: grid; grid-template-columns: repeat(auto-fill, minmax(6.5rem, 1fr)); gap: var(--space-2)">
      {#each iconNames as name (name)}
        <div style="display: grid; justify-items: center; gap: var(--space-1); padding: var(--space-2); border: 1px solid var(--line); border-radius: var(--radius-md); background: var(--surface-raised)">
          <Icon {name} size="lg" />
          <code style="font-size: var(--text-2xs); color: var(--ink-muted)">{name}</code>
        </div>
      {/each}
    </div>
  </ThemePair>
</Story>
