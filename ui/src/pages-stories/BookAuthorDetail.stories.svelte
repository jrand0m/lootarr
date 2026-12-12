<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import BookAuthorDetail from './BookAuthorDetail.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/Book Author Detail', component: BookAuthorDetail, parameters: fullscreen });
</script>

<Story name="Works by year desktop light" globals={desktopLight} />
<Story name="Works by year desktop dark" globals={desktopDark} />
<Story name="Works by year phone light" globals={phoneLight} />
<Story name="Works by year phone dark" globals={phoneDark} />
<Story name="Series grouping" args={{ view: 'series' }} globals={desktopLight} />
<Story name="No works yet" args={{ view: 'refreshing' }} globals={desktopLight} />
<Story name="Unreleased future work" args={{ view: 'future' }} globals={desktopLight} />
<Story name="Delete confirm" args={{ view: 'deleting' }} globals={desktopLight} />
<Story name="Rename preview" args={{ view: 'rename' }} globals={desktopLight} />
<Story name="Local work form" args={{ view: 'localWork' }} globals={desktopLight} />
