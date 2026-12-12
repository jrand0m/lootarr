<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import RemovalNote from './RemovalNote.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import { nowDate, NOW } from '../../../storybook/fixtures';

  const hour = 3_600_000;
  const at = new Date(NOW - 2 * hour);
  const { Story } = defineMeta({
    title: 'Molecules/RemovalNote',
    component: RemovalNote,
    tags: ['autodocs'],
    args: { at, client: 'qbittorrent', reason: 'imported and stopped', by: 'automation', filesKept: 3, filesRemoved: 1, now: nowDate },
  });
</script>

<Story name="Playground" />

<Story name="All states" asChild>
  <ThemePair>
    <Row label="Imported and stopped: the library keeps its files, the sample went"><RemovalNote {at} client="qbittorrent" reason="imported and stopped" by="automation" filesKept={3} filesRemoved={1} now={nowDate} /></Row>
    <Row label="Given up: the unfinished files went"><RemovalNote at={new Date(NOW - 26 * hour)} client="qbittorrent" reason="lootarr gave up on this download" by="automation" filesRemoved={14} now={nowDate} /></Row>
    <Row label="Cleanup, confirmed by the owner"><RemovalNote at={new Date(NOW - 5 * 60_000)} client="qbittorrent" reason="cleanup" by="you" filesRemoved={2} filesKept={10} now={nowDate} /></Row>
    <Row label="Kept files only: every file is in the library"><RemovalNote {at} client="qbittorrent" reason="imported, waited for a seeding slot past the limit" by="automation" filesKept={12} now={nowDate} /></Row>
  </ThemePair>
</Story>

<Story name="Reduced motion" asChild>
  <!-- The note never animates: under prefers-reduced-motion it renders exactly as here. -->
  <ThemePair label="Reduced motion">
    <Row label="Static line, no motion to stop"><RemovalNote {at} client="qbittorrent" reason="imported and stopped" by="automation" filesKept={3} now={nowDate} /></Row>
  </ThemePair>
</Story>

<Story name="Narrow" asChild>
  <div style="max-inline-size: 20rem">
    <ThemePair>
      <Row label="Wraps between parts on a phone"><RemovalNote {at} client="qbittorrent" reason="imported, waited for a seeding slot past the limit" by="automation" filesKept={12} filesRemoved={2} now={nowDate} /></Row>
    </ThemePair>
  </div>
</Story>
