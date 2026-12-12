<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import VariantPickerWidget from './VariantPickerWidget.svelte';
  import QueueListWidget from './QueueListWidget.svelte';
  import ChatViewWidget from './ChatViewWidget.svelte';
  import type { ChatViewData } from './types';
  import ThemePair from '../lib/storybook/ThemePair.svelte';
  import Row from '../lib/storybook/Row.svelte';
  import { queueListSample, variantPickerSample } from './samples';

  // Telegram widget templates: the page bodies `npm run build-telegram`
  // renders into src/telegram/dist/*.html, shown at a Telegram phone width (360 px).
  const chatView: ChatViewData = {
    photo: { title: 'Dockside', kind: 'movie' },
    lines: [[{ text: 'Dockside', style: 'bold' }, { text: ' (2026) is downloading' }], [{ text: '71% · 4.2 MB/s · 21 min left' }]],
    buttons: [[{ label: 'Pause', data: 'q:p:1' }, { label: 'Kill', data: 'q:k:1' }], [{ label: 'Open in lootarr', url: 'https://lootarr.example.org/#/activity/queue' }]],
  };
  const chatText: ChatViewData = {
    lines: [[{ text: 'Nothing is downloading.' }], [{ text: 'Use ' }, { text: '/add', style: 'code' }, { text: ' to add a movie.' }]],
    buttons: [],
  };
  const chatLong: ChatViewData = {
    photo: { title: 'The Extraordinarily Long and Winding Chronicle of the Harbour Master', kind: 'tv' },
    lines: [[{ text: 'The Extraordinarily Long and Winding Chronicle of the Harbour Master Who Counted Every Single Ship', style: 'bold' }], [{ text: 'S01E01–S01E12 · 12 episodes imported into /data/media/tv/The Extraordinarily Long and Winding Chronicle' }]],
    buttons: [[{ label: 'Search the missing episodes of this season now', data: 's:1' }], [{ label: 'Open', url: 'https://lootarr.example.org/#/library/series/7' }, { label: 'Dismiss', data: 'x' }]],
  };

  const { Story } = defineMeta({
    title: 'Templates/Telegram widgets',
    component: VariantPickerWidget,
    tags: ['autodocs'],
    args: { data: variantPickerSample },
  });
</script>

<Story name="Playground">
  {#snippet template(args)}<div class="phone"><VariantPickerWidget {...args} /></div>{/snippet}
</Story>

<Story name="Both widgets at Telegram width" asChild>
  <ThemePair>
    <Row label="Variant picker: auto-picks the default in 0:42">
      <div class="phone"><VariantPickerWidget data={variantPickerSample} /></div>
    </Row>
    <Row label="Queue cards: plain form actions per download">
      <div class="phone"><QueueListWidget data={queueListSample} /></div>
    </Row>
  </ThemePair>
</Story>

<Story name="Edge cases" asChild>
  <ThemePair>
    <Row label="Variant picker without auto-pick or cap">
      <div class="phone">
        <VariantPickerWidget data={{ ...variantPickerSample, title: undefined, cap: undefined, autoAcceptAt: undefined, defaultId: 'l2' }} />
      </div>
    </Row>
    <Row label="Queue with Pause and Kill only">
      <div class="phone"><QueueListWidget data={{ ...queueListSample, actions: ['pause', 'resume', 'kill'] }} /></div>
    </Row>
    <Row label="Empty queue">
      <div class="phone"><QueueListWidget data={{ ...queueListSample, downloads: [] }} /></div>
    </Row>
  </ThemePair>
</Story>

<Story name="Chat view: picture, text-only and long" asChild>
  <ThemePair>
    <Row label="Picture with caption and keyboard"><div class="phone"><ChatViewWidget data={chatView} /></div></Row>
    <Row label="Text only, no keyboard"><div class="phone"><ChatViewWidget data={chatText} /></div></Row>
    <Row label="Long title and long button labels"><div class="phone"><ChatViewWidget data={chatLong} /></div></Row>
  </ThemePair>
</Story>

<style>
  .phone { width: 360px; max-width: 100%; background: var(--surface-ground); }
</style>
