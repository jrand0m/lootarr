<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- The shipped System › Migration screen: sources named in the config, kind modes and past runs. -->
<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ScreenStory from './ScreenStory.svelte';
  import Migration from '../app/screens/system/Migration.svelte';
  import { fail, items, pending } from '../lib/storybook/fake-api';
  import { migrationRoutes } from '../lib/storybook/screen-fixtures';
  import { fullscreen, desktopLight, desktopDark, narrowLight, narrowDark, phoneLight, phoneDark } from './story-params';

  const loading = { ...migrationRoutes, 'migration/sources': pending, 'migration/modes': pending, 'migration/runs': pending };
  const failing = { ...migrationRoutes, 'migration/modes': fail(503, 'http_503', 'lootarr is restarting'), 'migration/runs': fail(503, 'http_503', 'lootarr is restarting') };
  const fresh = { ...migrationRoutes, 'migration/sources': items([]), 'migration/runs': items([]) };

  const { Story } = defineMeta({
    title: 'Pages/System Migration',
    component: ScreenStory,
    parameters: fullscreen,
    args: { screen: Migration, path: '/system/migration', routes: migrationRoutes },
  });
</script>

<Story name="Desktop light" globals={desktopLight} />
<Story name="Desktop dark" globals={desktopDark} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
<Story name="Phone light" globals={phoneLight} />
<Story name="Phone dark" globals={phoneDark} />
<Story name="Loading" args={{ routes: loading }} globals={desktopLight} />
<Story name="Server error" args={{ routes: failing }} globals={desktopDark} />
<Story name="No sources configured, no runs yet" args={{ routes: fresh }} globals={desktopLight} />
<Story name="No sources configured phone" args={{ routes: fresh }} globals={phoneDark} />
