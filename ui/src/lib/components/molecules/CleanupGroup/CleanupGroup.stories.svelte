<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import CleanupGroup from './CleanupGroup.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const imported = {
    title: 'Imported and finished',
    description: 'lootarr imported these and the client finished seeding them, or they waited for a seeding slot past the limit.',
    count: 540, size: 1.9e12, removable: 538, removableSize: 1.88e12, kept: 2,
  };
  const untracked = {
    title: 'Finished, added outside lootarr',
    description: 'Torrents added to the client by hand or by another app that finished downloading.',
    count: 31, size: 2.4e11, removable: 0, removableSize: 0, kept: 31,
  };

  const { Story } = defineMeta({ title: 'Molecules/CleanupGroup', component: CleanupGroup, tags: ['autodocs'], args: imported });
</script>

<Story name="Playground" />

<Story name="All states" asChild>
  <ThemePair>
    <Row label="Default"><CleanupGroup {...imported} /></Row>
    <Row label="Nothing removable (Remove is off)"><CleanupGroup {...untracked} /></Row>
    <Row label="Checking files"><CleanupGroup {...imported} removable={410} removableSize={1.41e12} kept={130} checking={128} /></Row>
    <Row label="Busy: removing"><CleanupGroup {...imported} busy /></Row>
    <Row label="Error"><CleanupGroup {...imported} error="qbittorrent is not answering. Nothing was removed; try again once it is back." /></Row>
  </ThemePair>
</Story>

<Story name="Keyboard" asChild>
  <!-- Tab reaches Review, then Remove; Enter or Space presses the focused one. Remove is skipped while off. -->
  <ThemePair label="Keyboard">
    <Row label="Tab: Review → Remove 538"><CleanupGroup {...imported} /></Row>
    <Row label="Tab: Review only (Remove is off)"><CleanupGroup {...untracked} /></Row>
  </ThemePair>
</Story>

<Story name="Reduced motion" asChild>
  <!-- Under prefers-reduced-motion the busy spinner holds still; nothing else moves. -->
  <ThemePair label="Reduced motion">
    <Row label="Busy, spinner still under reduced motion"><CleanupGroup {...imported} busy /></Row>
  </ThemePair>
</Story>
