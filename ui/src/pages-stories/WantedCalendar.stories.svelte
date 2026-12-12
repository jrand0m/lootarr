<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import WantedCalendar from './WantedCalendar.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Wanted Calendar', component: WantedCalendar, parameters: fullscreen });
</script>

<Story name="Week desktop light" globals={desktopLight} />
<Story name="Week desktop dark" globals={desktopDark} />
<Story name="Month with a season drop" args={{ view: 'month', drop: true }} globals={desktopLight} />
<Story name="Agenda phone light" args={{ view: 'agenda', date: new Date(2026, 10, 16) }} globals={phoneLight} />
<Story name="Agenda phone dark" args={{ view: 'agenda', date: new Date(2026, 10, 16) }} globals={phoneDark} />
<Story name="One kind shown" args={{ kinds: ['movie'] }} globals={desktopLight} />
<Story name="Empty week" args={{ empty: true }} globals={desktopLight} />
<Story name="Error" args={{ error: true }} globals={desktopLight} />
<Story name="Loading" args={{ loading: true }} globals={desktopLight} />
<Story name="Stale" args={{ stale: true }} globals={desktopDark} />
<Story name="Subscribe dialog" args={{ subscribe: true }} globals={desktopLight} />
