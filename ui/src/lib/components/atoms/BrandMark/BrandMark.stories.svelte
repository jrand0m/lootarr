<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import BrandMark from './BrandMark.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const { Story } = defineMeta({ title: 'Atoms/BrandMark', component: BrandMark, tags: ['autodocs'], args: { size: '4rem' } });
</script>

<Story name="Playground" />

<Story name="Sizes" asChild>
  <ThemePair>
    <Row label="16, 24, 32, 64 px">
      <BrandMark size="16px" />
      <BrandMark size="24px" />
      <BrandMark size="32px" />
      <BrandMark size="64px" />
    </Row>
    <Row label="Standing alone, with a label">
      <BrandMark size="32px" label="lootarr" />
    </Row>
  </ThemePair>
</Story>
