<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import LibraryMovies from './LibraryMovies.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Library Movies', component: LibraryMovies, parameters: fullscreen });
</script>

<Story name="Table desktop light" globals={desktopLight} />
<Story name="Table desktop dark" globals={desktopDark} />
<Story name="Table phone light" globals={phoneLight} />
<Story name="Table phone dark" globals={phoneDark} />
<Story name="Posters desktop light" args={{ view: 'posters' }} globals={desktopLight} />
<Story name="Posters desktop dark" args={{ view: 'posters' }} globals={desktopDark} />
<Story name="Posters phone light" args={{ view: 'posters' }} globals={phoneLight} />
<Story name="Posters phone dark" args={{ view: 'posters' }} globals={phoneDark} />
<Story name="Selection with bulk bar" args={{ selected: ['m1', 'm3', 'm8'] }} globals={desktopLight} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
