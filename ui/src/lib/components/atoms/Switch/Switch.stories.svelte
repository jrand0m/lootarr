<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import Switch from './Switch.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const { Story } = defineMeta({ title: 'Atoms/Switch', component: Switch, tags: ['autodocs'], args: { label: 'Enabled', checked: true } });
</script>

<Story name="Playground" />

<Story name="All states" asChild>
  <ThemePair>
    <Row label="Off, on, hidden label"><Switch label="RSS sync" /><Switch label="Automatic search" checked /><Switch label="Enable harbour-public" hideLabel checked /></Row>
    <Row label="Disabled"><Switch label="Managed by config" checked disabled /><Switch label="Off" disabled /></Row>
  </ThemePair>
</Story>
