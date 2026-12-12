<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import BookWorkDetail from './BookWorkDetail.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Book Work Detail', component: BookWorkDetail, parameters: fullscreen });
</script>

<Story name="Editions and ebook file desktop light" globals={desktopLight} />
<Story name="Editions and ebook file desktop dark" globals={desktopDark} />
<Story name="Editions and ebook file phone light" globals={phoneLight} />
<Story name="Editions and ebook file phone dark" globals={phoneDark} />
<Story name="Audiobook with 30 parts" args={{ view: 'audiobook' }} globals={desktopLight} />
<Story name="Editions not fetched yet" args={{ view: 'noEditions' }} globals={desktopLight} />
<Story name="Provider down" args={{ view: 'stale' }} globals={desktopLight} />
<Story name="Interactive search results" args={{ view: 'results' }} globals={desktopLight} />
<Story name="Local edition form" args={{ view: 'localEdition' }} globals={desktopLight} />
<Story name="Merge into another work" args={{ view: 'merge' }} globals={desktopLight} />
