<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsConnections from './SettingsConnections.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Connections', component: SettingsConnections, parameters: fullscreen });
</script>

<Story name="Notifications desktop light" globals={desktopLight} />
<Story name="Notifications desktop dark" globals={desktopDark} />
<Story name="Notifications phone light" globals={phoneLight} />
<Story name="Notifications phone dark" globals={phoneDark} />
<Story name="Media servers" args={{ view: 'mediaServers' }} globals={desktopLight} />
<Story name="Chat bots read-only" args={{ view: 'chatbots' }} globals={desktopDark} />
<Story name="Empty group" args={{ view: 'empty' }} globals={desktopLight} />
<Story name="Add notification" args={{ view: 'add' }} globals={desktopLight} />
<Story name="Send test failed" args={{ view: 'tested' }} globals={desktopDark} />
<Story name="Loading" args={{ view: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ view: 'error' }} globals={phoneDark} />
