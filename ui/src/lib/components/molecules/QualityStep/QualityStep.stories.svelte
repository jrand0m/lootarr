<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import QualityStep from './QualityStep.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const { Story } = defineMeta({
    title: 'Molecules/QualityStep',
    component: QualityStep,
    tags: ['autodocs'],
    args: { current: { quality: 'HDTV-720p', score: 0 }, cutoff: { quality: 'WEBDL-1080p', score: 0 } },
  });
</script>

<Story name="Playground" />

<Story name="Gaps" asChild>
  <ThemePair>
    <Row label="Quality gap"><QualityStep current={{ quality: 'HDTV-720p', score: 0 }} cutoff={{ quality: 'WEBDL-1080p', score: 0 }} /></Row>
    <Row label="Score gap"><QualityStep current={{ quality: 'WEBDL-1080p', score: 10 }} cutoff={{ quality: 'WEBDL-1080p', score: 100 }} /></Row>
    <Row label="Both"><QualityStep current={{ quality: 'HDTV-720p', score: -5 }} cutoff={{ quality: 'Bluray-1080p', score: 50 }} /></Row>
    <Row label="Small"><QualityStep size="sm" current={{ quality: 'MP3-320', score: 0 }} cutoff={{ quality: 'FLAC', score: 0 }} /></Row>
  </ThemePair>
</Story>

<Story name="Long names at 375 px" asChild>
  <ThemePair>
    <Row label="Wraps inside a phone column">
      <div style="width: 375px; max-width: 100%">
        <QualityStep current={{ quality: 'Remux-2160p HDR Dolby Vision', score: 1250 }} cutoff={{ quality: 'Bluray-2160p HDR10+ Atmos', score: 2500 }} />
      </div>
    </Row>
  </ThemePair>
</Story>
