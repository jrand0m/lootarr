<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import LibraryUnmapped from './LibraryUnmapped.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Library Unmapped files', component: LibraryUnmapped, parameters: fullscreen });
</script>

<Story name="Desktop light" args={{ scenario: 'grouped' }} globals={desktopLight} />
<Story name="Desktop dark" args={{ scenario: 'grouped' }} globals={desktopDark} />
<Story name="Phone light" args={{ scenario: 'grouped' }} globals={phoneLight} />
<Story name="Phone dark" args={{ scenario: 'grouped' }} globals={phoneDark} />
<Story name="Grouped by folder" args={{ scenario: 'grouped' }} globals={desktopLight} />
<Story name="Selection with bulk bar" args={{ scenario: 'selection' }} globals={desktopLight} />
<Story name="Adopt confirm" args={{ scenario: 'adopt-confirm' }} globals={desktopLight} />
<Story name="Bulk adopt in progress" args={{ scenario: 'bulk' }} globals={desktopLight} />
<Story name="Shadow kind" args={{ scenario: 'shadow' }} globals={desktopDark} />
<Story name="Ignored filter" args={{ scenario: 'ignored' }} globals={desktopLight} />
<Story name="Scanning" args={{ scenario: 'scanning' }} globals={desktopLight} />
<Story name="Not scanned yet" args={{ scenario: 'not-scanned' }} globals={desktopLight} />
<Story name="Unavailable root" args={{ scenario: 'grouped' }} globals={desktopDark} />
<Story name="Loading" args={{ scenario: 'loading' }} globals={desktopLight} />
<Story name="Empty" args={{ scenario: 'empty' }} globals={desktopLight} />
<Story name="Error" args={{ scenario: 'error' }} globals={desktopLight} />
<Story name="Stale" args={{ scenario: 'stale' }} globals={desktopLight} />
<Story name="Disconnected" args={{ scenario: 'disconnected' }} globals={desktopLight} />
