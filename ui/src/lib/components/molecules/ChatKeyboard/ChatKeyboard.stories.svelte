<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ChatKeyboard from './ChatKeyboard.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import { fixtureNamed } from '../../../../telegram/fixtures';

  const breach = fixtureNamed('status--breach-buttons');
  const info = [
    [{ label: 'ℹ️ k7m2', data: 't:1' }, { label: 'ℹ️ p4xw', data: 't:2' }, { label: 'ℹ️ h8rt', data: 't:3' }, { label: 'ℹ️ a2bc', data: 't:4' }],
    [{ label: 'ℹ️ m9n3', data: 't:5' }, { label: 'ℹ️ q5rs', data: 't:6' }],
    [{ label: '🔄 Refresh', data: 't:7' }],
  ];

  const { Story } = defineMeta({ title: 'Molecules/ChatKeyboard', component: ChatKeyboard, tags: ['autodocs'], args: { rows: info } });
</script>

<Story name="Playground">
  {#snippet template(args)}<div class="phone"><ChatKeyboard {...args} /></div>{/snippet}
</Story>

<Story name="Rows and limits" asChild>
  <ThemePair>
    <Row label="Four per row, equal widths, then Refresh"><div class="phone"><ChatKeyboard rows={info} /></div></Row>
    <Row label="Link and press keys"><div class="phone"><ChatKeyboard rows={[[{ label: '⬇️ Download', data: 't:1' }, { label: '↗', url: 'https://www.imdb.com/title/tt0000001/' }], [{ label: '‹ Back', data: 't:2' }]]} /></div></Row>
    <Row label="Over the limits: keys marked"><div class="phone"><ChatKeyboard rows={breach.message.buttons ?? []} limits={breach.limits} /></div></Row>
  </ThemePair>
</Story>

<style>
  .phone { width: 360px; max-width: 100%; }
</style>
