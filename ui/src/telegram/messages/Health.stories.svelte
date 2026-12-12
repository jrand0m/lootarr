<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import FixtureList from './FixtureList.svelte';
  import { claimed, claims } from './claims';
  import { samplesNamed } from '../fixtures';

  // The health command: all good, waits only, failing and warning, folders, modes; the fix
  // buttons and the link to the deployment, and what a press answers.
  const { Story } = defineMeta({ title: 'Telegram messages/Health', component: FixtureList });
</script>

<Story name="Every sample" asChild><FixtureList {...claimed(claims.Health)} /></Story>

<Story name="With fix buttons and the link" asChild>
  <FixtureList label="With fix buttons and the link" fixtures={samplesNamed('health--fixes', 'health--fixed', 'health--still-failing')} />
</Story>

<Story name="All healthy" asChild><FixtureList label="All healthy" fixtures={samplesNamed('health--all-good')} /></Story>
