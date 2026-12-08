<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import VocabularyTable from './VocabularyTable.svelte';
  import ThemePair from '../../lib/storybook/ThemePair.svelte';

  // Every mark of the bot's vocabulary, read from its marks file.
  const { Story } = defineMeta({ title: 'Telegram messages/Vocabulary', component: VocabularyTable });
</script>

<Story name="Every mark" asChild>
  <ThemePair label="Vocabulary"><VocabularyTable /></ThemePair>
</Story>
