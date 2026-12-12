<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsConfiguration from './SettingsConfiguration.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Configuration', component: SettingsConfiguration, parameters: fullscreen });
</script>

<Story name="File applied desktop light" globals={desktopLight} />
<Story name="File applied desktop dark" globals={desktopDark} />
<Story name="File applied phone light" globals={phoneLight} />
<Story name="File applied phone dark" globals={phoneDark} />
<Story name="Last apply failed" args={{ view: 'failed' }} globals={desktopLight} />
<Story name="Ignored variables and arguments" args={{ view: 'ignored' }} globals={desktopDark} />
<Story name="Environment variables" args={{ view: 'env', format: 'env' }} globals={desktopLight} />
<Story name="Command-line arguments" args={{ view: 'args' }} globals={desktopLight} />
<Story name="Built-in defaults" args={{ view: 'defaults' }} globals={desktopLight} />
<Story name="Include defaults" args={{ full: true }} globals={desktopDark} />
<Story name="Env preview phone" args={{ format: 'env' }} globals={phoneDark} />
<Story name="Loading" args={{ view: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ view: 'error' }} globals={desktopDark} />
<Story name="Disconnected" args={{ view: 'offline' }} globals={desktopLight} />
