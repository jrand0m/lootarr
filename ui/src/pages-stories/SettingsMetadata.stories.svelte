<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsMetadata from './SettingsMetadata.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Metadata', component: SettingsMetadata, parameters: fullscreen });
</script>

<Story name="List desktop light" globals={desktopLight} />
<Story name="List desktop dark" globals={desktopDark} />
<Story name="List phone light" globals={phoneLight} />
<Story name="List phone dark" globals={phoneDark} />
<Story name="Managed provider open" args={{ view: 'managed' }} globals={desktopLight} />
<Story name="Failing provider open" args={{ view: 'failing' }} globals={desktopDark} />
<Story name="Failing provider open phone" args={{ view: 'failing' }} globals={phoneLight} />
<Story name="Add provider" args={{ view: 'add' }} globals={desktopLight} />
<Story name="Empty" args={{ view: 'empty' }} globals={desktopLight} />
<Story name="Loading" args={{ view: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ view: 'error' }} globals={desktopDark} />
