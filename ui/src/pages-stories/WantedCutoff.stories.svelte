<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import WantedCutoff from './WantedCutoff.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Wanted Cutoff', component: WantedCutoff, parameters: fullscreen });
</script>

<Story name="Desktop light" globals={desktopLight} />
<Story name="Desktop dark" globals={desktopDark} />
<Story name="Phone light" globals={phoneLight} />
<Story name="Phone dark" globals={phoneDark} />
<Story name="Selection with bulk bar" args={{ selected: ['c0', 'c2', 'c5'] }} globals={desktopLight} />
<Story name="Search all with estimate" args={{ searchAllOpen: true }} globals={desktopDark} />
<Story name="Shadow mode" args={{ shadow: true }} globals={desktopLight} />
<Story name="Stale" args={{ stale: true }} globals={desktopLight} />
<Story name="Empty" args={{ empty: true }} globals={desktopLight} />
<Story name="Empty phone" args={{ empty: true }} globals={phoneDark} />
<Story name="Error" args={{ error: true }} globals={desktopLight} />
<Story name="Loading" args={{ loading: true }} globals={desktopLight} />
