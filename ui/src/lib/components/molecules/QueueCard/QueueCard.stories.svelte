<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import QueueCard from './QueueCard.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import type { QueueCardData } from './QueueCard.svelte';
  const now = Date.parse('2026-11-22T14:05:00Z');
  const downloading: QueueCardData = {
    id: 'd1', title: 'The Long Haul', kind: 'tv', subtitle: 'S02E03 · Customs', state: 'downloading',
    progress: 0.46, size: 4.7e9, downloaded: 2.16e9, speed: 12.4e6, eta: 205, href: '#queue/qbit/d1',
  };
  const stalled: QueueCardData = {
    id: 'd2', title: 'Dockside', kind: 'movie', subtitle: '2026 · 2160p WEB-DL', state: 'stalled', reason: 'no peers for 2h',
    progress: 0.81, size: 18.2e9, downloaded: 14.7e9, speed: 0,
    rule: { badge: 'stalled', at: now + 245_000, action: 'Removes' },
  };
  const season: QueueCardData = {
    id: 'd3', title: 'The Long Haul', kind: 'tv', subtitle: 'S01 · 13 episodes', state: 'import-blocked', reason: 'sample only',
    size: 21e9, rule: { badge: 'stuck-import', at: now + 3 * 3600_000, action: 'Retries', dryRun: true },
  };
  const paused: QueueCardData = {
    id: 'd4', title: 'Harbour Lights', kind: 'music', subtitle: 'Album · 11 tracks · FLAC', state: 'queued', paused: true, held: true,
    progress: 0.1, size: 412e6, downloaded: 41e6,
  };
  const metadata: QueueCardData = {
    id: 'd5', title: 'A Very Long Book Title About Container Shipping and the Ports That Changed Everything', kind: 'book',
    subtitle: 'EPUB', state: 'downloading', shadow: true, reason: 'fetching metadata',
  };
  const downplayed: QueueCardData = {
    id: 'd7', title: 'Quay Street', kind: 'movie', subtitle: '2025 · 1080p', state: 'queued', downplayed: true, position: 187,
    progress: 0.02, size: 9.1e9, downloaded: 0.2e9,
  };
  const nextUp: QueueCardData = { ...downloading, id: 'd8', position: 1 };
  const done: QueueCardData = { id: 'd6', title: '港の灯り', kind: 'music', subtitle: 'Album · 9 tracks', state: 'imported', size: 98e6 };
  const stuck: QueueCardData = {
    id: 'd9', title: 'Harbour.Lights.S02.1080p.WEB-DL.DDP5.1.H.264-GRP', kind: 'tv', state: 'import-blocked', reason: 'download has no linked series',
    size: 21e9, attention: { reason: 'unlinked', message: 'Not linked to a library item: lootarr cannot import it', assignable: true },
  };
  const { Story } = defineMeta({ title: 'Molecules/QueueCard', component: QueueCard, tags: ['autodocs'], args: { download: downloading, now } });
</script>

<Story name="Playground">
  {#snippet template(args)}<div class="w"><QueueCard {...args} onaction={() => {}} /></div>{/snippet}
</Story>

<Story name="All states" asChild>
  <ThemePair>
    <Row label="Downloading"><div class="w"><QueueCard download={downloading} {now} onaction={() => {}} /></div></Row>
    <Row label="Stalled, rule acts in 4:05"><div class="w"><QueueCard download={stalled} {now} onaction={() => {}} /></div></Row>
    <Row label="Import blocked, dry-run rule, artwork fallback"><div class="w"><QueueCard download={season} {now} art={null} onaction={() => {}} /></div></Row>
    <Row label="Paused and held"><div class="w"><QueueCard download={paused} {now} onaction={() => {}} /></div></Row>
    <Row label="Shadow, metadata pending, long title"><div class="w"><QueueCard download={metadata} {now} onaction={() => {}} /></div></Row>
    <Row label="Downplayed, at the bottom of the client queue"><div class="w"><QueueCard download={downplayed} {now} onaction={() => {}} /></div></Row>
    <Row label="First in the client queue"><div class="w"><QueueCard download={nextUp} {now} onaction={() => {}} /></div></Row>
    <Row label="Stuck: not linked, Assign offered"><div class="w"><QueueCard download={stuck} {now} onaction={() => {}} /></div></Row>
    <Row label="Imported (no actions), CJK title"><div class="w"><QueueCard download={done} {now} onaction={() => {}} /></div></Row>
    <Row label="Read-only (no handler, as in a Telegram widget)"><div class="w"><QueueCard download={stalled} {now} /></div></Row>
    <Row label="Limited actions"><div class="w"><QueueCard download={downloading} {now} actions={['pause', 'kill']} onaction={() => {}} /></div></Row>
  </ThemePair>
</Story>

<style>
  .w { width: min(100%, 22rem); }
</style>
