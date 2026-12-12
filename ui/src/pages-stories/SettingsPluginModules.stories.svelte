<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsPluginModules from './SettingsPluginModules.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Plugin Modules', component: SettingsPluginModules, parameters: fullscreen });
</script>

<Story name="List desktop light" globals={desktopLight} />
<Story name="List desktop dark" globals={desktopDark} />
<Story name="List phone light" globals={phoneLight} />
<Story name="List phone dark" globals={phoneDark} />
<Story name="Locked by config" args={{ view: 'locked' }} globals={desktopLight} />
<Story name="Locked by config phone" args={{ view: 'locked' }} globals={phoneDark} />
<Story name="Empty" args={{ view: 'empty' }} globals={desktopLight} />
<Story name="Loading" args={{ view: 'loading' }} globals={desktopDark} />
<Story name="Error" args={{ view: 'error' }} globals={desktopLight} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
