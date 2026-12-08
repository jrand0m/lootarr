<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import TelegramLimits from './TelegramLimits.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import { fixtureNamed } from '../../../../telegram/fixtures';

  const mixed = fixtureNamed('status--mixed');
  const text = fixtureNamed('status--breach-text');
  const buttons = fixtureNamed('status--breach-buttons');

  const { Story } = defineMeta({
    title: 'Molecules/TelegramLimits',
    component: TelegramLimits,
    tags: ['autodocs'],
    args: { message: mixed.message, limits: mixed.limits },
  });
</script>

<Story name="Playground">
  {#snippet template(args)}<div class="phone"><TelegramLimits {...args} /></div>{/snippet}
</Story>

<Story name="Within and over" asChild>
  <ThemePair>
    <Row label="Within every limit"><div class="phone"><TelegramLimits message={mixed.message} limits={mixed.limits} /></div></Row>
    <Row label="A caption counts against 1,024"><div class="phone"><TelegramLimits message={{ ...mixed.message, photo: { source: 'poster' } }} limits={mixed.limits} /></div></Row>
    <Row label="Over the text limit"><div class="phone"><TelegramLimits message={text.message} limits={text.limits} /></div></Row>
    <Row label="Over the button limits"><div class="phone"><TelegramLimits message={buttons.message} limits={buttons.limits} /></div></Row>
  </ThemePair>
</Story>

<style>
  .phone { width: 360px; max-width: 100%; }
</style>
