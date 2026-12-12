<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SystemBackups from './SystemBackups.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/System Backups', component: SystemBackups, parameters: fullscreen });
</script>

<Story name="Desktop light" args={{ scenario: 'archives' }} globals={desktopLight} />
<Story name="Desktop dark" args={{ scenario: 'archives' }} globals={desktopDark} />
<Story name="Phone light" args={{ scenario: 'archives' }} globals={phoneLight} />
<Story name="Phone dark" args={{ scenario: 'archives' }} globals={phoneDark} />
<Story name="Empty" args={{ scenario: 'empty' }} globals={desktopLight} />
<Story name="Schedule off" args={{ scenario: 'scheduleOff' }} globals={desktopLight} />
<Story name="Backing up" args={{ scenario: 'backingUp' }} globals={desktopLight} />
<Story name="Restore pending" args={{ scenario: 'restorePending' }} globals={desktopLight} />
<Story name="Restore failed" args={{ scenario: 'restoreFailed' }} globals={desktopDark} />
<Story name="Restored" args={{ scenario: 'restored' }} globals={desktopLight} />
<Story name="Loading" args={{ scenario: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ scenario: 'error' }} globals={desktopLight} />
<Story name="Stale" args={{ scenario: 'stale' }} globals={phoneLight} />
<Story name="Confirm download" args={{ scenario: 'archives', ask: 'download' }} globals={desktopLight} />
<Story name="Confirm restore" args={{ scenario: 'archives', ask: 'restore' }} globals={desktopLight} />
<Story name="Confirm delete newest" args={{ scenario: 'archives', ask: 'delete' }} globals={desktopDark} />
