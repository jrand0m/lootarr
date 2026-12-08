<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import CopyableValue from './CopyableValue.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const { Story } = defineMeta({
    title: 'Atoms/CopyableValue',
    component: CopyableValue,
    tags: ['autodocs'],
    args: { label: 'iCal URL', value: 'http://lootarr.lan/api/v1/calendar.ics' },
  });
</script>

<Story name="Playground" />

<Story name="Variants" asChild>
  <ThemePair>
    <Row label="URL"><CopyableValue label="Torznab URL" value="http://lootarr.lan/api/v1/torznab/harbour-public" /></Row>
    <Row label="Secret (masked until shown)"><CopyableValue label="API key" value="c0rs-4f9a2e71b3d8460a9e12" secret /></Row>
    <Row label="Plain text"><CopyableValue label="Version" value="lootarr 0.4.0 (linux/arm64)" mono={false} /></Row>
  </ThemePair>
</Story>
