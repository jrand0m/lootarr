<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SystemFederation from './SystemFederation.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/System Federation', component: SystemFederation, parameters: fullscreen });
</script>

<Story name="Healthy" args={{ scenario: 'healthy' }} globals={desktopLight} />
<Story name="Healthy dark" args={{ scenario: 'healthy' }} globals={desktopDark} />
<Story name="Healthy phone" args={{ scenario: 'healthy' }} globals={phoneLight} />
<Story name="Degraded peer" args={{ scenario: 'degraded' }} globals={desktopLight} />
<Story name="Degraded peer phone dark" args={{ scenario: 'degraded' }} globals={phoneDark} />
<Story name="Mode mismatch" args={{ scenario: 'mismatch' }} globals={desktopLight} />
<Story name="Transfers" args={{ scenario: 'transfers' }} globals={desktopLight} />
<Story name="Offers" args={{ scenario: 'offers' }} globals={desktopLight} />
<Story name="Backfill" args={{ scenario: 'backfill' }} globals={desktopLight} />
<Story name="Backfill dark" args={{ scenario: 'backfill' }} globals={desktopDark} />
<Story name="Backfill phone" args={{ scenario: 'backfill' }} globals={phoneLight} />
<Story name="Empty" args={{ scenario: 'empty' }} globals={desktopLight} />
<Story name="Off" args={{ scenario: 'off' }} globals={desktopLight} />
<Story name="Off phone dark" args={{ scenario: 'off' }} globals={phoneDark} />
<Story name="Narrow desktop light" args={{ scenario: 'healthy' }} globals={narrowLight} />
<Story name="Narrow desktop dark" args={{ scenario: 'healthy' }} globals={narrowDark} />
