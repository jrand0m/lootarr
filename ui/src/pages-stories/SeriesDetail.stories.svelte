<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SeriesDetail from './SeriesDetail.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Series detail', component: SeriesDetail, parameters: fullscreen });
</script>

<Story name="Seasons desktop light" globals={desktopLight} />
<Story name="Seasons desktop dark" globals={desktopDark} />
<Story name="Seasons phone light" globals={phoneLight} />
<Story name="Seasons phone dark" globals={phoneDark} />
<Story name="Season search desktop light" args={{ search: true }} globals={desktopLight} />
<Story name="Season search phone dark" args={{ search: true }} globals={phoneDark} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
