<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ProfileScoreTable from './ProfileScoreTable.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import { musicScores, profileScores } from '../../../storybook/search-fixtures';

  const { Story } = defineMeta({ title: 'Organisms/ProfileScoreTable', component: ProfileScoreTable, tags: ['autodocs'], args: { scores: profileScores } });
</script>

<Story name="Playground" />

<Story name="Video profiles" asChild>
  <ThemePair>
    <Row label="Accepted, quality outside the profile, rejected by a format, under the minimum">
      <div style="width: 100%"><ProfileScoreTable scores={profileScores} /></div>
    </Row>
  </ThemePair>
</Story>

<Story name="Music profiles" asChild>
  <ThemePair>
    <Row label="A FLAC album in two music profiles"><div style="width: 100%"><ProfileScoreTable scores={musicScores} /></div></Row>
  </ThemePair>
</Story>

<Story name="Rejected format" asChild>
  <ThemePair>
    <Row label="A matched format rejects the title"><div style="width: 100%"><ProfileScoreTable scores={profileScores.slice(2, 3)} /></div></Row>
  </ThemePair>
</Story>

<Story name="Not allowed quality" asChild>
  <ThemePair>
    <Row label="The title's quality is in none of the profile's groups"><div style="width: 100%"><ProfileScoreTable scores={profileScores.slice(1, 2)} /></div></Row>
  </ThemePair>
</Story>

<Story name="Empty" asChild>
  <ThemePair>
    <Row label="No profiles yet"><div style="width: 100%"><ProfileScoreTable scores={[]} /></div></Row>
  </ThemePair>
</Story>
