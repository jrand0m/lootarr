<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsAutomation from './SettingsAutomation.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Automation', component: SettingsAutomation, parameters: fullscreen });
</script>

<Story name="Default" globals={desktopLight} />
<Story name="Default dark" globals={desktopDark} />
<Story name="Phone" globals={phoneLight} />
<Story name="Managed rule" args={{ variant: 'managed' }} globals={desktopLight} />
<Story name="Read-only settings with locks" args={{ variant: 'locked' }} globals={desktopLight} />
<Story name="Loading" args={{ variant: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ variant: 'error' }} globals={desktopDark} />
<Story name="Disconnected (stale)" args={{ variant: 'disconnected' }} globals={desktopLight} />
