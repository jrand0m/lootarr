<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ManagedValue from './ManagedValue.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const { Story } = defineMeta({
    title: 'Atoms/ManagedValue', component: ManagedValue, tags: ['autodocs'],
    args: { value: 'Shadow', managed: { key: 'mediaKinds.tv.mode', kind: 'file', file: '/config/lootarr.yml' } },
  });
</script>

<Story name="Playground" />

<Story name="Sources" asChild>
  <ThemePair>
    <Row label="Config file"><ManagedValue value="Shadow" managed={{ key: 'mediaKinds.tv.mode', kind: 'file', file: '/config/lootarr.yml' }} /></Row>
    <Row label="Command-line arguments"><ManagedValue value="Active" managed={{ key: 'mediaKinds.movie.mode', kind: 'args', name: '--mediaKinds.movie.mode' }} /></Row>
    <Row label="Environment variable"><ManagedValue value="Shadow" managed={{ key: 'mediaKinds.tv.mode', kind: 'env', name: 'LOOTARR_MEDIAKINDS_TV_MODE' }} /></Row>
    <Row label="Source unknown"><ManagedValue value="Config" managed={{ key: 'indexers.nzbgeek' }} /></Row>
    <Row label="Lock only (inside a field)"><ManagedValue managed={{ key: 'indexers.nzbgeek.api_key', kind: 'env', name: 'LOOTARR_INDEXERS_NZBGEEK_API_KEY' }} /></Row>
    <Row label="Medium"><ManagedValue size="md" value="Shadow" managed={{ key: 'mediaKinds.tv.mode', kind: 'file', file: '/config/lootarr.yml' }} /></Row>
  </ThemePair>
</Story>
