<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SettingsMetadataBooks from './SettingsMetadataBooks.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Settings Metadata Books', component: SettingsMetadataBooks, parameters: fullscreen });
</script>

<Story name="Profiles with built-ins locked" globals={desktopLight} />
<Story name="Profiles dark" globals={desktopDark} />
<Story name="Profiles phone" globals={phoneLight} />
<Story name="Edit form with errors" args={{ view: 'errors' }} globals={desktopLight} />
<Story name="No book provider" args={{ view: 'noProvider' }} globals={desktopLight} />
<Story name="Books disabled" args={{ view: 'disabled' }} globals={desktopLight} />
