<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ChatBubble from './ChatBubble.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import { fixtureNamed } from '../../../../telegram/fixtures';

  const status = fixtureNamed('status--mixed').message.lines;
  const movie = [
    [{ text: '🎬 ' }, { text: 'Dockside (2026)', style: 'bold' as const }],
    [{ text: '⭐ 7.8/10 · 2h 15m' }],
    [{ text: 'A harbour pilot finds a ship that should not exist.', style: 'italic' as const }],
  ];

  const { Story } = defineMeta({ title: 'Molecules/ChatBubble', component: ChatBubble, tags: ['autodocs'], args: { lines: movie } });
</script>

<Story name="Playground">
  {#snippet template(args)}<div class="phone"><ChatBubble {...args} /></div>{/snippet}
</Story>

<Story name="Text and caption" asChild>
  <ThemePair>
    <Row label="Text message: the bot's status lines"><div class="phone"><ChatBubble lines={status} /></div></Row>
    <Row label="Picture with the lines as its caption"><div class="phone"><ChatBubble lines={movie} photo={{ title: 'Dockside', kind: 'movie' }} /></div></Row>
    <Row label="Album cover"><div class="phone"><ChatBubble lines={[[{ text: 'OK Computer', style: 'bold' }]]} photo={{ title: 'OK Computer', kind: 'music' }} /></div></Row>
  </ThemePair>
</Story>

<style>
  .phone { width: 360px; max-width: 100%; }
</style>
