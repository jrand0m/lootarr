<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsDownloadClient from './SettingsDownloadClient.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Download Client', component: SettingsDownloadClient, parameters: fullscreen });
</script>

<Story name="Locked by the config file desktop light" globals={desktopLight} />
<Story name="Locked by the config file desktop dark" globals={desktopDark} />
<Story name="Locked by the config file phone light" globals={phoneLight} />
<Story name="Locked by environment variables" args={{ view: 'env' }} globals={phoneDark} />
<Story name="Added here" args={{ view: 'editable' }} globals={desktopLight} />
<Story name="Added here phone" args={{ view: 'editable' }} globals={phoneDark} />
<Story name="Editing" args={{ view: 'edit' }} globals={desktopLight} />
<Story name="Test passed" args={{ view: 'passed' }} globals={desktopLight} />
<Story name="Test failed" args={{ view: 'failed' }} globals={desktopDark} />
<Story name="Paused" args={{ view: 'paused' }} globals={desktopLight} />
<Story name="Speed limits set" args={{ view: 'limits' }} globals={desktopDark} />
<Story name="Alternative speed on" args={{ view: 'alt' }} globals={desktopLight} />
<Story name="Unreachable" args={{ view: 'unreachable' }} globals={desktopLight} />
<Story name="Loading" args={{ view: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ view: 'error' }} globals={desktopDark} />
