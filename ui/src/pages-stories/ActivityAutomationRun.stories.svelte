<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ActivityAutomationRun from './ActivityAutomationRun.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Activity Automation Run', component: ActivityAutomationRun, parameters: fullscreen });
</script>

<Story name="Finished with a deferred candidate" globals={desktopLight} />
<Story name="Finished phone" globals={phoneLight} />
<Story name="Running" args={{ variant: 'running' }} globals={desktopDark} />
<Story name="Interrupted" args={{ variant: 'interrupted' }} globals={desktopLight} />
<Story name="Rule no longer available" args={{ variant: 'gone' }} globals={desktopLight} />
<Story name="Loading" args={{ variant: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ variant: 'error' }} globals={desktopDark} />
<Story name="Disconnected (stale)" args={{ variant: 'disconnected' }} globals={desktopLight} />
