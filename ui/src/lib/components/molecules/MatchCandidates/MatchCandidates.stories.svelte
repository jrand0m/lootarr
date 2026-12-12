<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import MatchCandidates from './MatchCandidates.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import { harbourLights, harbourMaster, movieCandidates } from '../../../storybook/assign-fixtures';
  const { Story } = defineMeta({ title: 'Molecules/MatchCandidates', component: MatchCandidates, tags: ['autodocs'],
    args: { candidates: movieCandidates, value: 'movie:1', allowNone: true } });
</script>

<Story name="Playground">
  {#snippet template(args)}<div class="w"><MatchCandidates {...args} /></div>{/snippet}
</Story>

<Story name="Cases" asChild>
  <ThemePair>
    <Row label="Movies: one named by the release, one found by search"><div class="w"><MatchCandidates candidates={movieCandidates} value="movie:1" allowNone /></div></Row>
    <Row label="Series picked: season 2 proposed from S02 in the name"><div class="w"><MatchCandidates candidates={[harbourLights, harbourMaster]} value="tv:7" units={harbourLights.links.map((l) => l.id)} /></div></Row>
    <Row label="Phone width"><div class="phone"><MatchCandidates candidates={[harbourLights]} value="tv:7" units={harbourLights.links.map((l) => l.id)} allowNone /></div></Row>
  </ThemePair>
</Story>

<style>
  .w { width: min(36rem, 100%); }
  .phone { width: 20rem; }
</style>
