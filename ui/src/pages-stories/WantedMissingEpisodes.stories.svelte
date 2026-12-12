<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- The shipped Wanted › Missing › TV screen; one episode title is long. -->
<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ScreenStory from './ScreenStory.svelte';
  import MissingEpisodes from '../app/screens/wanted/MissingEpisodes.svelte';
  import { fail, pending } from '../lib/storybook/fake-api';
  import { emptyRoutes, every, screenRoutes } from '../lib/storybook/screen-fixtures';
  import { fullscreen, desktopLight, desktopDark, narrowLight, narrowDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({
    title: 'Pages/Wanted Missing Episodes',
    component: ScreenStory,
    parameters: fullscreen,
    args: { screen: MissingEpisodes, path: '/wanted/missing/tv', routes: screenRoutes },
  });
</script>

<Story name="Desktop light" globals={desktopLight} />
<Story name="Desktop dark" globals={desktopDark} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
<Story name="Phone light" globals={phoneLight} />
<Story name="Phone dark" globals={phoneDark} />
<Story name="Loading" args={{ routes: every(pending) }} globals={desktopLight} />
<Story name="Loading phone dark" args={{ routes: every(pending) }} globals={phoneDark} />
<Story name="Server error" args={{ routes: every(fail(503, 'http_503', 'lootarr is restarting')) }} globals={desktopLight} />
<Story name="Server error dark" args={{ routes: every(fail(503, 'http_503', 'lootarr is restarting')) }} globals={desktopDark} />
<Story name="Empty" args={{ routes: emptyRoutes }} globals={desktopLight} />
<Story name="Empty phone dark" args={{ routes: emptyRoutes }} globals={phoneDark} />
