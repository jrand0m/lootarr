<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SourceProgressStrip from './SourceProgressStrip.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import type { SourceProgress } from './SourceProgressStrip.svelte';
  const done: SourceProgress[] = [
    { id: 'a', name: 'NZBgeek', state: 'ok', count: 38, ms: 840 },
    { id: 'b', name: 'DrunkenSlug', state: 'ok', count: 21, ms: 1320 },
    { id: 'c', name: 'Harbour Torrents', state: 'ok', count: 0, ms: 410 },
    { id: 'd', name: 'Pier Public', state: 'skipped', reason: 'no TV categories' },
    { id: 'e', name: 'OldDock', state: 'failed', reason: 'timed out after 15 s' },
  ];
  const live: SourceProgress[] = done.map((s, i) => (i < 2 ? s : { id: s.id, name: s.name, state: i === 2 ? 'running' : 'pending' }));
  const slot = '2026-11-30T17:05:00Z';
  const waits: SourceProgress[] = [
    { id: 'a', name: 'NZBgeek', state: 'ok', count: 38, ms: 840, final: true },
    { id: 'b', name: 'Harbour Torrents', state: 'queued', until: slot },
    { id: 'c', name: 'Pier Public', state: 'queued', until: slot, final: true, reason: 'rate limited: next request slot is after the search budget' },
    { id: 'd', name: 'OldDock', state: 'timeout', reason: 'no answer within 1m0s', final: true },
  ];
  const slotNow = Date.parse('2026-11-30T16:40:00Z');
  const laterNow = Date.parse('2026-11-30T21:30:00Z');
  const laterDays: SourceProgress[] = [
    { id: 'a', name: 'NZBgeek', state: 'ok', count: 0, ms: 840, final: true },
    { id: 'b', name: 'BT Etree', state: 'queued', until: '2026-12-01T15:06:00Z', final: true, reason: 'rate limited: next request slot is after the search budget' },
    { id: 'c', name: 'Pier Public', state: 'queued', until: '2026-12-03T09:30:00Z', final: true, reason: 'rate limited: next request slot is after the search budget' },
    { id: 'd', name: 'OldDock', state: 'failed', reason: 'HTTP 503', final: true },
    { id: 'e', name: 'Harbour Torrents', state: 'skipped', reason: 'query limit reached', final: true },
  ];
  const storedNow = Date.parse('2026-12-04T12:00:00Z');
  const stored: SourceProgress[] = [
    { id: 'a', name: 'Knaben', state: 'ok', count: 41, ms: 3, final: true, cachedAt: '2026-12-04T09:10:00Z' },
    { id: 'b', name: 'The Pirate Bay', state: 'ok', count: 12, ms: 2, final: true, cachedAt: '2026-12-04T11:40:00Z' },
    { id: 'c', name: 'Harbour Torrents', state: 'ok', count: 7, ms: 920, final: true },
  ];
  const skips: SourceProgress[] = [
    { id: 'a', name: 'NZBgeek', state: 'ok', count: 38, ms: 840, final: true },
    { id: 'b', name: 'Harbour Torrents', state: 'skipped', reason: 'waiting out a rate limit', until: slot, final: true },
    { id: 'c', name: 'Pier Public', state: 'skipped', reason: 'query limit used up', until: slot, untilLabel: 'resets', final: true },
    { id: 'd', name: 'OldDock', state: 'skipped', reason: 'switched off', final: true },
    { id: 'e', name: 'Book Barge', state: 'skipped', reason: 'serves no movie categories', final: true },
  ];
  const { Story } = defineMeta({ title: 'Molecules/SourceProgressStrip', component: SourceProgressStrip, tags: ['autodocs'], args: { sources: done, label: 'Indexers' } });
</script>

<Story name="Playground" />

<Story name="All states" asChild>
  <ThemePair>
    <Row label="Searching"><SourceProgressStrip sources={live} label="Indexers" /></Row>
    <Row label="All answered, one skipped, one failed"><SourceProgressStrip sources={done} label="Indexers" /></Row>
    <Row label="Rate-limit waits and a timeout"><SourceProgressStrip sources={waits} label="Indexers" now={slotNow} /></Row>
    <Row label="Waits ending on other days; failed, queued and skipped counted apart"><SourceProgressStrip sources={laterDays} label="Indexers" now={laterNow} /></Row>
    <Row label="Answered from stored results"><SourceProgressStrip sources={stored} label="Indexers" now={storedNow} onrefresh={() => {}} /></Row>
    <Row label="Compact (strip only)"><SourceProgressStrip sources={live} label="Indexers" compact /></Row>
    <Row label="Migration sources"><SourceProgressStrip label="Sources" unit="objects" sources={[{ id: 's', name: 'Sonarr export', state: 'ok', count: 412, ms: 2300 }, { id: 'r', name: 'Radarr export', state: 'running' }]} /></Row>
    <Row label="Migration, plus lootarr's own settings"><SourceProgressStrip label="Sources read" unit="objects" own={1} sources={[{ id: 's', name: 'Sonarr', state: 'ok', count: 5240, ms: 2300 }, { id: 'r', name: 'Radarr', state: 'ok', count: 451, ms: 1900 }]} /></Row>
  </ThemePair>
</Story>

<Story name="Skipped with reasons" asChild>
  <ThemePair>
    <SourceProgressStrip sources={skips} label="Indexers" now={slotNow} />
  </ThemePair>
</Story>
