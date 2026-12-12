<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- The shipped Dashboard: attention list, active downloads, tiles, health and recent history. -->
<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ScreenStory from './ScreenStory.svelte';
  import Dashboard from '../app/screens/dashboard/Dashboard.svelte';
  import { fail, pending } from '../lib/storybook/fake-api';
  import { emptyRoutes, every, screenRoutes } from '../lib/storybook/screen-fixtures';
  import { fullscreen, desktopLight, desktopDark, narrowLight, narrowDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({
    title: 'Pages/Dashboard',
    component: ScreenStory,
    parameters: fullscreen,
    args: { screen: Dashboard, path: '/', routes: screenRoutes },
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
<Story name="Health failing, rest loaded" args={{ routes: { ...screenRoutes, 'health/integrations': fail(502, 'health.unavailable', 'The health checker did not answer') } }} globals={desktopDark} />
<Story name="History still loading" args={{ routes: { ...screenRoutes, history: pending } }} globals={narrowLight} />
