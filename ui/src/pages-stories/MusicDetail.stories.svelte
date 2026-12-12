<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import MusicDetail from './MusicDetail.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark, narrowLight, narrowDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Music detail', component: MusicDetail, parameters: fullscreen });
</script>

<Story name="Artist desktop light" globals={desktopLight} />
<Story name="Artist desktop dark" globals={desktopDark} />
<Story name="Artist phone light" globals={phoneLight} />
<Story name="Artist with releases outside the profile" args={{ all: true }} globals={desktopLight} />
<Story name="Album desktop light" args={{ page: 'album' }} globals={desktopLight} />
<Story name="Album phone dark" args={{ page: 'album' }} globals={phoneDark} />
<Story name="Album interactive search desktop light" args={{ page: 'album', search: true }} globals={desktopLight} />
<Story name="Album interactive search phone dark" args={{ page: 'album', search: true }} globals={phoneDark} />
<Story name="Narrow desktop light" globals={narrowLight} />
<Story name="Narrow desktop dark" globals={narrowDark} />
