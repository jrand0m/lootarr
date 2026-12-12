<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import BookImport from './BookImport.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Book Import', component: BookImport, parameters: fullscreen });
</script>

<Story name="Low-confidence candidates" globals={desktopLight} />
<Story name="Low-confidence candidates dark" globals={desktopDark} />
<Story name="Audiobook part reorder phone" args={{ view: 'parts' }} globals={phoneLight} />
<Story name="Different book" args={{ view: 'different' }} globals={desktopLight} />
<Story name="No candidates" args={{ view: 'none' }} globals={desktopLight} />
