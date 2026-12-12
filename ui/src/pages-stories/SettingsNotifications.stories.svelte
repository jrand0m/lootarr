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
<Story name="Pushover tab" args={{ tab: 'pushover' }} globals={desktopLight} />
<Story name="Webhook tab" args={{ tab: 'webhook' }} globals={desktopDark} />
<Story name="Raw URL tab desktop light" args={{ tab: 'raw' }} globals={desktopLight} />
<Story name="Raw URL tab phone dark" args={{ tab: 'raw' }} globals={phoneDark} />
<Story name="ntfy tab desktop dark" args={{ tab: 'ntfy' }} globals={desktopDark} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
<Story name="Send test passed" args={{ view: 'passed' }} globals={desktopLight} />
<Story name="Send test failed" args={{ view: 'failed' }} globals={desktopDark} />
<Story name="Save anyway" args={{ view: 'confirm' }} globals={desktopLight} />
<Story name="Locked by config" args={{ view: 'locked' }} globals={desktopLight} />
<Story name="Media server" args={{ view: 'mediaServer' }} globals={desktopLight} />
<Story name="Chat bot read-only" args={{ view: 'chatbot' }} globals={phoneLight} />
<Story name="Loading" args={{ view: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ view: 'error' }} globals={desktopDark} />
