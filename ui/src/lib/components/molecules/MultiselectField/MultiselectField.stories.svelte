<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import MultiselectField from './MultiselectField.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  const options = [
    { value: '5030', label: 'TV SD' }, { value: '5040', label: 'TV HD' }, { value: '5045', label: 'TV UHD' },
    { value: '5070', label: 'TV Anime' }, { value: '5080', label: 'TV Documentary' }, { value: '5020', label: 'TV Foreign' },
  ];
  const grouped = [
    { value: 'any', label: 'Any device', exclusive: true }, { value: 'atv', label: 'Apple TV 4K (1st gen)', group: 'Apple' },
    { value: 'atv3', label: 'Apple TV 4K (3rd gen)', group: 'Apple' }, { value: 'ps5', label: 'PlayStation 5', group: 'Consoles' },
    { value: 'xsx', label: 'Xbox Series X', group: 'Consoles' },
  ];
  const { Story } = defineMeta({ title: 'Molecules/MultiselectField', component: MultiselectField, tags: ['autodocs'], args: { label: 'Categories searched', value: ['5030', '5040'], options, columns: 2 } });
</script>

<Story name="Playground" />

<Story name="All states" asChild>
  <ThemePair>
    <Row label="Two columns"><MultiselectField label="Categories searched" value={['5030', '5040']} {options} columns={2} help="Newznab categories lootarr asks this indexer for." /></Row>
    <Row label="Required, none selected"><MultiselectField label="Categories searched" value={[]} options={options.slice(0, 3)} required /></Row>
    <Row label="Error"><MultiselectField label="Categories searched" value={['5080']} options={options.slice(0, 4)} error="Pick at least one TV category this indexer supports." /></Row>
    <Row label="Managed by config"><MultiselectField label="Categories searched" value={['5040', '5045']} options={options.slice(0, 3)} managed="indexers.nzbgeek.categories" /></Row>
    <Row label="Drift"><MultiselectField label="Categories searched" value={['5040']} options={options.slice(0, 3)} drift="The config file also lists TV UHD." /></Row>
    <Row label="Option groups, exclusive option"><MultiselectField label="Devices" value={['ps5', 'atv']} options={grouped} columns={2} /></Row>
    <Row label="Disabled"><MultiselectField label="Categories searched" value={[]} options={options.slice(0, 3)} disabled /></Row>
  </ThemePair>
</Story>
