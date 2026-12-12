<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsPluginModule from './SettingsPluginModule.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Plugin Module', component: SettingsPluginModule, parameters: fullscreen });
</script>

<Story name="Detail desktop light" globals={desktopLight} />
<Story name="Detail desktop dark" globals={desktopDark} />
<Story name="Detail phone light" globals={phoneLight} />
<Story name="Detail phone dark" globals={phoneDark} />
<Story name="Locked by config" args={{ view: 'locked' }} globals={desktopLight} />
<Story name="Failed to load" args={{ view: 'failed' }} globals={desktopDark} />
<Story name="Not installed" args={{ view: 'missing' }} globals={desktopLight} />
<Story name="Loading" args={{ view: 'loading' }} globals={phoneLight} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
