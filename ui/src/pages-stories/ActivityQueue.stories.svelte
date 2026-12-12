<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ActivityQueue from './ActivityQueue.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Activity Queue', component: ActivityQueue, parameters: fullscreen });
</script>

<Story name="Desktop light" globals={desktopLight} />
<Story name="Desktop dark" globals={desktopDark} />
<Story name="Phone light" globals={phoneLight} />
<Story name="Phone dark" globals={phoneDark} />
<Story name="Kill confirm open" args={{ killOpen: true }} globals={desktopLight} />
<Story name="Kill confirm open phone" args={{ killOpen: true }} globals={phoneDark} />
<Story name="After kill, toast with undo" args={{ toastShown: true }} globals={desktopLight} />
<Story name="After kill, toast with undo phone" args={{ toastShown: true }} globals={phoneLight} />
<Story name="After downplay, new order and toast" args={{ downplayed: true }} globals={desktopLight} />
<Story name="After downplay, new order and toast dark" args={{ downplayed: true }} globals={desktopDark} />
<Story name="After downplay phone" args={{ downplayed: true }} globals={phoneLight} />
<Story name="No client queue to reorder" args={{ noQueue: true }} globals={desktopLight} />
<Story name="No client queue to reorder phone" args={{ noQueue: true }} globals={phoneDark} />
<Story name="State sorted A to Z" args={{ stateSort: 'asc' }} globals={desktopLight} />
<Story name="State sorted Z to A" args={{ stateSort: 'desc' }} globals={desktopLight} />
<Story name="State grouped" args={{ stateSort: 'natural' }} globals={desktopLight} />
<Story name="State grouped dark" args={{ stateSort: 'natural' }} globals={desktopDark} />
<Story name="State sorted Z to A dark" args={{ stateSort: 'desc' }} globals={desktopDark} />
<Story name="State grouped phone" args={{ stateSort: 'natural' }} globals={phoneLight} />
<Story name="State sorted A to Z phone" args={{ stateSort: 'asc' }} globals={phoneDark} />
<Story name="Stuck downloads" args={{ stuck: true }} globals={desktopLight} />
<Story name="Stuck downloads dark" args={{ stuck: true }} globals={desktopDark} />
<Story name="Stuck downloads phone" args={{ stuck: true }} globals={phoneLight} />
<Story name="Assign dialog open" args={{ assignOpen: true }} globals={desktopLight} />
<Story name="Assign dialog open phone" args={{ assignOpen: true }} globals={phoneDark} />
<Story name="Bulk assign open" args={{ bulkOpen: true }} globals={desktopLight} />
<Story name="Bulk assign open phone" args={{ bulkOpen: true }} globals={phoneLight} />
<Story name="Untracked downloads" args={{ untrackedOpen: true }} globals={desktopLight} />
<Story name="Untracked downloads phone" args={{ untrackedOpen: true }} globals={phoneLight} />
<Story name="Adopt dialog open" args={{ adoptOpen: true }} globals={desktopLight} />
<Story name="Empty" args={{ empty: true }} globals={desktopLight} />
<Story name="Empty phone" args={{ empty: true }} globals={phoneDark} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
