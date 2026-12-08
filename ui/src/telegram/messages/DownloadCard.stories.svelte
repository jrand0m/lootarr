<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import FixtureList from './FixtureList.svelte';
  import { claimed, claims } from './claims';

  // The download card: each status, prioritised, seeding, with and without a picture, stale, held.
  const { Story } = defineMeta({ title: 'Telegram messages/Download card', component: FixtureList });
</script>

<Story name="Every sample" asChild><FixtureList {...claimed(claims.DownloadCard)} /></Story>
