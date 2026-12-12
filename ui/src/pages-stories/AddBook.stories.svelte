<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import AddBook from './AddBook.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Add Book', component: AddBook, parameters: fullscreen });
</script>

<Story name="Author search results" globals={desktopLight} />
<Story name="Author search results dark" globals={desktopDark} />
<Story name="Author search results phone" globals={phoneLight} />
<Story name="ISBN result" args={{ view: 'isbn' }} globals={desktopLight} />
<Story name="Already in library" args={{ view: 'owned' }} globals={desktopLight} />
<Story name="No metadata provider" args={{ view: 'noProvider' }} globals={desktopLight} />
<Story name="Provider error" args={{ view: 'providerError' }} globals={desktopLight} />
<Story name="Form with field errors" args={{ view: 'errors' }} globals={desktopLight} />
