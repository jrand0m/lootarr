<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsPluginCatalogue from './SettingsPluginCatalogue.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Plugin Catalogue', component: SettingsPluginCatalogue, parameters: fullscreen });
</script>

<Story name="Catalogue desktop light" globals={desktopLight} />
<Story name="Catalogue desktop dark" globals={desktopDark} />
<Story name="Catalogue phone light" globals={phoneLight} />
<Story name="Catalogue phone dark" globals={phoneDark} />
<Story name="Stale copy" args={{ view: 'stale' }} globals={desktopLight} />
<Story name="Fetch failed, no copy" args={{ view: 'failed' }} globals={desktopDark} />
<Story name="Locked by config" args={{ view: 'locked' }} globals={desktopLight} />
<Story name="Install refused" args={{ view: 'refused' }} globals={phoneLight} />
<Story name="Loading" args={{ view: 'loading' }} globals={desktopLight} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
