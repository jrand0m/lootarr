<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SystemLogs from './SystemLogs.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/System Logs', component: SystemLogs, parameters: fullscreen });
</script>

<Story name="Desktop light" globals={desktopLight} />
<Story name="Desktop dark" globals={desktopDark} />
<Story name="Phone light" globals={phoneLight} />
<Story name="Phone dark" globals={phoneDark} />
<Story name="Loading the viewer" args={{ loading: true }} globals={desktopLight} />
<Story name="Live tail" args={{ live: true }} globals={desktopDark} />
<Story name="Disconnected" args={{ connection: 'offline' }} globals={phoneLight} />
<Story name="Filters from the URL" args={{ minLevel: 'warn', module: 'indexer', text: 'request' }} globals={desktopLight} />
<Story name="Paused" args={{ paused: true }} globals={desktopLight} />
<Story name="No log file" args={{ noFile: true }} globals={desktopDark} />
<Story name="Error loading" args={{ failed: true }} globals={desktopLight} />
<Story name="Empty" args={{ empty: true }} globals={phoneDark} />
<Story name="Dropped lines" args={{ dropped: 37 }} globals={desktopLight} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
