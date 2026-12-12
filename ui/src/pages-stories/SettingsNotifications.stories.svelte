<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsNotifications from './SettingsNotifications.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Notifications', component: SettingsNotifications, parameters: fullscreen });
</script>

<Story name="Desktop light" globals={desktopLight} />
<Story name="Desktop dark" globals={desktopDark} />
<Story name="Phone light" globals={phoneLight} />
<Story name="Phone dark" globals={phoneDark} />
<Story name="Raw URL tab desktop light" args={{ tab: 'raw' }} globals={desktopLight} />
<Story name="Raw URL tab phone dark" args={{ tab: 'raw' }} globals={phoneDark} />
<Story name="ntfy tab desktop dark" args={{ tab: 'ntfy' }} globals={desktopDark} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
