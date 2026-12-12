<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SignIn from './SignIn.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Sign in', component: SignIn, parameters: fullscreen });
</script>

<Story name="Desktop light" globals={desktopLight} />
<Story name="Desktop dark" globals={desktopDark} />
<Story name="Phone light" globals={phoneLight} />
<Story name="Phone dark" globals={phoneDark} />
<Story name="Wrong password" args={{ state: 'wrong' }} globals={desktopLight} />
<Story name="Wait after repeated failures, phone" args={{ state: 'wait' }} globals={phoneDark} />
<Story name="Session expired, reverse proxy notice" args={{ expired: true, proxy: true }} globals={desktopDark} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
