<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import LibraryMusic from './LibraryMusic.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Library Music', component: LibraryMusic, parameters: fullscreen });
</script>

<Story name="Artists desktop light" globals={desktopLight} />
<Story name="Artists desktop dark" globals={desktopDark} />
<Story name="Artists phone light" globals={phoneLight} />
<Story name="Artists phone dark" globals={phoneDark} />
<Story name="Selection with bulk bar" args={{ selected: ['a1', 'a3'] }} globals={desktopLight} />
<Story name="Empty" args={{ empty: true }} globals={desktopLight} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
