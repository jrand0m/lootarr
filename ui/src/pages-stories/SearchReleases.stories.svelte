<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SearchReleases from './SearchReleases.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Search Releases', component: SearchReleases, parameters: fullscreen, args: { view: 'partial' } });
</script>

<Story name="Desktop light" globals={desktopLight} />
<Story name="Desktop dark" globals={desktopDark} />
<Story name="Phone light" globals={phoneLight} />
<Story name="Phone dark" globals={phoneDark} />
<Story name="Idle" args={{ view: 'idle' }} globals={desktopLight} />
<Story name="Searching" args={{ view: 'searching' }} globals={desktopLight} />
<Story name="Partial" args={{ view: 'partial' }} globals={desktopDark} />
<Story name="All failed" args={{ view: 'failed' }} globals={desktopLight} />
<Story name="No indexers" args={{ view: 'noIndexers' }} globals={desktopLight} />
<Story name="Kind filter" args={{ view: 'kind' }} globals={desktopLight} />
<Story name="Grab dialog open" args={{ view: 'grab' }} globals={desktopLight} />
<Story name="Grab dialog open, phone" args={{ view: 'grab' }} globals={phoneDark} />
