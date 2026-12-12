<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import LibraryRecycle from './LibraryRecycle.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Library Recycle area', component: LibraryRecycle, parameters: fullscreen });
</script>

<Story name="Desktop light" args={{ scenario: 'dry-run' }} globals={desktopLight} />
<Story name="Desktop dark" args={{ scenario: 'dry-run' }} globals={desktopDark} />
<Story name="Phone light" args={{ scenario: 'dry-run' }} globals={phoneLight} />
<Story name="Phone dark" args={{ scenario: 'live' }} globals={phoneDark} />
<Story name="Purge dry-run banner" args={{ scenario: 'dry-run' }} globals={desktopLight} />
<Story name="Purge live with expiry countdowns" args={{ scenario: 'live' }} globals={desktopLight} />
<Story name="Selection with bulk bar" args={{ scenario: 'selection' }} globals={desktopLight} />
<Story name="Restore confirm (occupied)" args={{ scenario: 'restore' }} globals={desktopLight} />
<Story name="Purge confirm" args={{ scenario: 'purge' }} globals={desktopDark} />
<Story name="Unavailable root and gone rows" args={{ scenario: 'live' }} globals={desktopDark} />
<Story name="Loading" args={{ scenario: 'loading' }} globals={desktopLight} />
<Story name="Empty" args={{ scenario: 'empty' }} globals={desktopLight} />
<Story name="Error" args={{ scenario: 'error' }} globals={desktopLight} />
<Story name="Stale" args={{ scenario: 'stale' }} globals={desktopLight} />
<Story name="Disconnected" args={{ scenario: 'disconnected' }} globals={desktopLight} />
