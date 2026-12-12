<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import FixtureList from './FixtureList.svelte';
  import { missingTypes, fixturesOf, samplesNamed } from '../fixtures';

  // The golden messages the decisions page shows, rendered as the bot wrote them.
  const { Story } = defineMeta({ title: 'Telegram messages/Decisions', component: FixtureList });
</script>

<Story name="Line anatomy" asChild><FixtureList label="Line anatomy" fixtures={samplesNamed('status--mixed')} /></Story>

<Story name="Bar steps" asChild><FixtureList label="Bar steps" fixtures={samplesNamed('status--edge-0', 'status--edge-steps', 'status--edge-100')} /></Story>

<Story name="Legend" asChild><FixtureList label="Legend" fixtures={samplesNamed('help--typical')} /></Story>

<Story name="Search results" asChild>
  <FixtureList label="Search results" fixtures={samplesNamed('results--typical', 'results--in-library', 'results--music', 'results--paged')} />
</Story>

<Story name="Item cards" asChild>
  <FixtureList label="Item cards" fixtures={samplesNamed('item--movie', 'item--series', 'season--typical', 'artist--typical', 'album--typical')} />
</Story>

<Story name="Info keyboard and card" asChild>
  <FixtureList label="Info keyboard and card" fixtures={[...samplesNamed('status--mixed'), ...fixturesOf('card')]} missing={missingTypes(['card'])} />
</Story>

<Story name="Receipt and progress" asChild>
  <FixtureList label="Receipt and progress" fixtures={fixturesOf('progress')} missing={missingTypes(['progress'])} />
</Story>

<Story name="Fix buttons and the link" asChild>
  <FixtureList label="Fix buttons and the link" fixtures={samplesNamed('health--fixes', 'health--fixed', 'health--still-failing')} />
</Story>
