<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ChatKey from './ChatKey.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const { Story } = defineMeta({
    title: 'Atoms/ChatKey',
    component: ChatKey,
    tags: ['autodocs'],
    args: { button: { label: '🔄 Refresh', data: 't:F3GSTHN6OGNDQFKR' } },
  });
</script>

<Story name="Playground">
  {#snippet template(args)}<div class="keys"><ChatKey {...args} /></div>{/snippet}
</Story>

<Story name="Every kind" asChild>
  <ThemePair>
    <Row label="Press key"><div class="keys"><ChatKey button={{ label: 'ℹ️ k7m2', data: 't:1' }} /></div></Row>
    <Row label="Link key: opens the page in a new tab"><div class="keys"><ChatKey button={{ label: 'IMDb', url: 'https://www.imdb.com/title/tt0000001/' }} /></div></Row>
    <Row label="Arrow key: opens the page to check it"><div class="keys"><ChatKey button={{ label: '↗', url: 'https://www.imdb.com/title/tt0000001/' }} /></div></Row>
    <Row label="A long label ends in an ellipsis"><div class="keys"><ChatKey button={{ label: 'Long Haul <Director’s Cut> (2011) · Season 4 · 8 episodes' }} /></div></Row>
    <Row label="Over the limit"><div class="keys"><ChatKey button={{ label: 'ℹ️ q5rs', data: 't:2' }} over /></div></Row>
  </ThemePair>
</Story>

<style>
  .keys { display: flex; width: 12rem; }
</style>
