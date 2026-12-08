<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ChatSpan from './ChatSpan.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const { Story } = defineMeta({
    title: 'Atoms/ChatSpan',
    component: ChatSpan,
    tags: ['autodocs'],
    args: { span: { text: 'Family Guy S18E02', style: 'bold' } },
  });
</script>

<Story name="Playground" />

<Story name="Every style" asChild>
  <ThemePair>
    <Row label="Plain"><span><ChatSpan span={{ text: '📺 🟢 🟩🟨⬜⬜⬜ ' }} /></span></Row>
    <Row label="Bold: the name"><span><ChatSpan span={{ text: 'The Expanse S03', style: 'bold' }} /></span></Row>
    <Row label="Italic: a note"><span><ChatSpan span={{ text: 'held until the indexer is back', style: 'italic' }} /></span></Row>
    <Row label="Code: the handle, tap to copy"><span><ChatSpan span={{ text: 'p4xw', style: 'code' }} /></span></Row>
    <Row label="Link to an https page"><span><ChatSpan span={{ text: 'IMDb', style: 'link', url: 'https://www.imdb.com/title/tt0000001/' }} /></span></Row>
    <Row label="Any other address stays text"><span><ChatSpan span={{ text: 'local page', style: 'link', url: 'http://example.org/' }} /></span></Row>
    <Row label="Markup stays text"><span><ChatSpan span={{ text: 'Long Haul <Director’s Cut>', style: 'bold' }} /></span></Row>
  </ThemePair>
</Story>
