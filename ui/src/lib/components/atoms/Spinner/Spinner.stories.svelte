<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import Spinner from './Spinner.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const { Story } = defineMeta({ title: 'Atoms/Spinner', component: Spinner, tags: ['autodocs'] });
</script>

<Story name="Sizes" asChild>
  <ThemePair>
    <Row label="Inline busy mark (decorative, or labelled)">
      <Spinner size="sm" /><Spinner /><Spinner size="lg" label="Testing connection" />
      <span style="color: var(--accent-ink)"><Spinner /></span>
    </Row>
  </ThemePair>
</Story>
