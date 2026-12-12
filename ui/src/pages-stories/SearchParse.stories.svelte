<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import SearchParse from './SearchParse.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Search Parse', component: SearchParse, parameters: fullscreen, args: { view: 'one' } });
</script>

<Story name="Desktop light" globals={desktopLight} />
<Story name="Desktop dark" globals={desktopDark} />
<Story name="Phone light" globals={phoneLight} />
<Story name="Phone dark" globals={phoneDark} />
<Story name="Empty" args={{ view: 'empty' }} globals={desktopLight} />
<Story name="One title" args={{ view: 'one' }} globals={desktopLight} />
<Story name="Fifty titles" args={{ view: 'fifty' }} globals={desktopLight} />
<Story name="Music title" args={{ view: 'music' }} globals={desktopDark} />
<Story name="From Show parse" args={{ view: 'fromRow' }} globals={desktopLight} />
<Story name="Error" args={{ view: 'error' }} globals={desktopLight} />
