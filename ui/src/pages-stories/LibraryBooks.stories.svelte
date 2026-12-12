<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import LibraryBooks from './LibraryBooks.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Library Books', component: LibraryBooks, parameters: fullscreen });
</script>

<Story name="Authors desktop light" globals={desktopLight} />
<Story name="Authors desktop dark" globals={desktopDark} />
<Story name="Authors phone light" globals={phoneLight} />
<Story name="Authors phone dark" globals={phoneDark} />
<Story name="Empty" args={{ view: 'empty' }} globals={desktopLight} />
<Story name="Loading" args={{ view: 'loading' }} globals={desktopLight} />
<Story name="Error" args={{ view: 'error' }} globals={desktopLight} />
<Story name="Shadow mode" args={{ view: 'shadow' }} globals={desktopLight} />
<Story name="Mass editor open" args={{ view: 'editing' }} globals={desktopLight} />
<Story name="Five hundred authors" args={{ view: 'large' }} globals={desktopLight} />
