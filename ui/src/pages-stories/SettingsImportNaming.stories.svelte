<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsImportNaming from './SettingsImportNaming.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Import Naming', component: SettingsImportNaming, parameters: fullscreen });
</script>

<Story name="Three kinds desktop light" globals={desktopLight} />
<Story name="Three kinds desktop dark" globals={desktopDark} />
<Story name="Three kinds phone light" globals={phoneLight} />
<Story name="Three kinds phone dark" globals={phoneDark} />
<Story name="Music disabled" args={{ view: 'two' }} globals={desktopLight} />
<Story name="Loading" args={{ view: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ view: 'error' }} globals={desktopDark} />
