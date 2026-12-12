<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsDownloadClients from './SettingsDownloadClients.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Download Clients', component: SettingsDownloadClients, parameters: fullscreen });
</script>

<Story name="Mixed sources desktop light" globals={desktopLight} />
<Story name="Mixed sources desktop dark" globals={desktopDark} />
<Story name="Mixed sources phone light" globals={phoneLight} />
<Story name="Mixed sources phone dark" globals={phoneDark} />
<Story name="Managed by config" args={{ view: 'managed' }} globals={desktopLight} />
<Story name="Added here and failing" args={{ view: 'failing' }} globals={desktopDark} />
<Story name="Test failed" args={{ view: 'tested' }} globals={desktopLight} />
<Story name="Add client" args={{ view: 'add' }} globals={desktopLight} />
<Story name="Add client phone" args={{ view: 'add' }} globals={phoneDark} />
<Story name="Empty" args={{ view: 'empty' }} globals={desktopLight} />
<Story name="Empty phone" args={{ view: 'empty' }} globals={phoneDark} />
<Story name="Loading" args={{ view: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ view: 'error' }} globals={desktopDark} />
<Story name="Disconnected" args={{ view: 'offline' }} globals={desktopLight} />
