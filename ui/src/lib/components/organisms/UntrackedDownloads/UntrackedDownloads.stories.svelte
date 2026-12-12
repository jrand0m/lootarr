<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import UntrackedDownloads from './UntrackedDownloads.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import { manyUntracked, untrackedItems } from '../../../storybook/assign-fixtures';
  const { Story } = defineMeta({ title: 'Organisms/UntrackedDownloads', component: UntrackedDownloads, tags: ['autodocs'],
    args: { items: untrackedItems, open: true } });
</script>

<Story name="Playground">
  {#snippet template(args)}<UntrackedDownloads {...args} onassign={() => {}} />{/snippet}
</Story>

<Story name="Open" asChild>
  <ThemePair><UntrackedDownloads items={untrackedItems} open onassign={() => {}} /></ThemePair>
</Story>

<Story name="Collapsed" asChild>
  <ThemePair><UntrackedDownloads items={untrackedItems} onassign={() => {}} /></ThemePair>
</Story>

<Story name="Long list, paged and filtered" asChild>
  <ThemePair><UntrackedDownloads items={manyUntracked} open onassign={() => {}} /></ThemePair>
</Story>

<Story name="A client could not be listed" asChild>
  <ThemePair><UntrackedDownloads items={untrackedItems.slice(0, 2)} unreachable={['box']} open onassign={() => {}} /></ThemePair>
</Story>

<Story name="Phone width" asChild>
  <div style="width: 22rem"><UntrackedDownloads items={untrackedItems} open onassign={() => {}} /></div>
</Story>
