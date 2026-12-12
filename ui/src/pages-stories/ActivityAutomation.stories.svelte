<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ActivityAutomation from './ActivityAutomation.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Activity Automation', component: ActivityAutomation, parameters: fullscreen });
</script>

<Story name="Rules" globals={desktopLight} />
<Story name="Rules dark" globals={desktopDark} />
<Story name="Rules phone" globals={phoneLight} />
<Story name="Managed rule" args={{ variant: 'managed' }} globals={desktopLight} />
<Story name="Confirm live" args={{ variant: 'confirm' }} globals={desktopDark} />
<Story name="Loading" args={{ variant: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ variant: 'error' }} globals={desktopLight} />
<Story name="Disconnected (stale)" args={{ variant: 'disconnected' }} globals={desktopDark} />
<Story name="Actions" args={{ tab: 'actions' }} globals={desktopLight} />
<Story name="Actions phone" args={{ tab: 'actions' }} globals={phoneDark} />
<Story name="Actions filtered (last 24 h)" args={{ tab: 'actions', variant: 'filtered' }} globals={desktopLight} />
<Story name="Action evidence open" args={{ tab: 'actions', variant: 'evidence' }} globals={desktopLight} />
<Story name="Undo refused" args={{ tab: 'actions', variant: 'refused' }} globals={desktopDark} />
<Story name="Empty actions" args={{ tab: 'actions', variant: 'empty' }} globals={desktopLight} />
