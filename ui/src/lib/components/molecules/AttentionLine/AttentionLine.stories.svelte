<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import AttentionLine from './AttentionLine.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import { attentions } from '../../../storybook/assign-fixtures';
  const { Story } = defineMeta({ title: 'Molecules/AttentionLine', component: AttentionLine, tags: ['autodocs'],
    args: { attention: attentions.unlinked, title: 'Dockside.2026.2160p.WEB-DL-GRP' } });
</script>

<Story name="Playground">
  {#snippet template(args)}<AttentionLine {...args} onassign={() => {}} />{/snippet}
</Story>

<Story name="All reasons" asChild>
  <ThemePair>
    <Row label="Not linked"><AttentionLine attention={attentions.unlinked} title="Dockside" onassign={() => {}} /></Row>
    <Row label="Another app's category"><AttentionLine attention={attentions.foreign} title="Dockside" onassign={() => {}} /></Row>
    <Row label="Import blocked"><AttentionLine attention={attentions.blocked} title="Dockside" onassign={() => {}} /></Row>
    <Row label="Kind in shadow mode (no Assign)"><AttentionLine attention={attentions.shadow} title="Dockside" onassign={() => {}} /></Row>
    <Row label="Compact, in a 16rem cell"><span style="display:block;width:16rem"><AttentionLine attention={attentions.foreign} title="Dockside" compact onassign={() => {}} /></span></Row>
    <Row label="Read-only"><AttentionLine attention={attentions.unlinked} title="Dockside" /></Row>
  </ThemePair>
</Story>
