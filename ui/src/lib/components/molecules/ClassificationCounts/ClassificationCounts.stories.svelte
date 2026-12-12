<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ClassificationCounts from './ClassificationCounts.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const { Story } = defineMeta({
    title: 'Molecules/ClassificationCounts',
    component: ClassificationCounts,
    tags: ['autodocs'],
    args: { counts: { acted: 5, deferred: 1 } },
  });
</script>

<Story name="Default" asChild>
  <ThemePair>
    <Row label="live run with a cap"><ClassificationCounts counts={{ acted: 5, deferred: 1 }} /></Row>
    <Row label="dry run"><ClassificationCounts counts={{ 'would-act': 3 }} /></Row>
    <Row label="every kind"><ClassificationCounts counts={{ acted: 2, 'would-act': 1, deferred: 4, ambiguous: 1 }} /></Row>
  </ThemePair>
</Story>

<Story name="Empty" asChild>
  <ThemePair><Row label="a run that found nothing"><ClassificationCounts counts={{}} /></Row></ThemePair>
</Story>

<Story name="Linked" asChild>
  <ThemePair>
    <Row label="each count opens its actions">
      <ClassificationCounts counts={{ acted: 5, deferred: 1 }} href={(c) => `#/activity/automation?tab=actions&classification=${c}`} />
    </Row>
  </ThemePair>
</Story>

<Story name="Compact" asChild>
  <ThemePair><Row label="table cell"><ClassificationCounts counts={{ acted: 5, deferred: 1 }} compact /></Row></ThemePair>
</Story>
