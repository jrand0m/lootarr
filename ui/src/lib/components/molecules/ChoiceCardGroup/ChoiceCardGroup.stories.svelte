<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ChoiceCardGroup from './ChoiceCardGroup.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  const devices = [
    { value: 'any', label: 'Any device', exclusive: true, description: 'Plays everywhere: small, simple files.' },
    { value: 'appleTv4kGen1', label: 'Apple TV 4K (1st gen, 2017)', group: 'Apple' },
    { value: 'appleTv4kGen3Wifi', label: 'Apple TV 4K (3rd gen, 2022, Wi-Fi)', group: 'Apple' },
    { value: 'fireTvStick4kGen2', label: 'Fire TV Stick 4K (2nd gen)', group: 'Amazon' },
    { value: 'ps5', label: 'PlayStation 5', group: 'Consoles' },
    { value: 'xboxSeriesX', label: 'Xbox Series X', group: 'Consoles' },
  ];
  const sizes = [
    { value: 'low', label: 'Low', description: 'Small files; fine on phones and small TVs. About 2 GB per movie.' },
    { value: 'medium', label: 'Medium', description: 'Good on most TVs. About 6 GB per movie.' },
    { value: 'high', label: 'High', description: 'Great on big TVs. About 12 GB per movie at 1080p, 16 GB in 4K.' },
    { value: 'ultra', label: 'Ultra', description: 'Best picture, large files. About 30 GB per movie.' },
  ];
  const { Story } = defineMeta({ title: 'Molecules/ChoiceCardGroup', component: ChoiceCardGroup, tags: ['autodocs'],
    args: { label: 'Which devices do you watch on?', value: ['any'], options: devices, min: 1 } });
</script>

<Story name="Playground" />

<Story name="All states" asChild>
  <ThemePair>
    <Row label="Grouped, exclusive default"><ChoiceCardGroup label="Which devices do you watch on?" value={['any']} options={devices} min={1} /></Row>
    <Row label="Several chosen"><ChoiceCardGroup label="Which devices do you watch on?" value={['ps5', 'appleTv4kGen1']} options={devices} min={1} /></Row>
    <Row label="Described, ungrouped"><ChoiceCardGroup label="How big should files be?" value={['medium']} options={sizes} min={1} help="Each size becomes one profile." /></Row>
    <Row label="Max reached"><ChoiceCardGroup label="Pick two" value={['low', 'medium']} options={sizes} max={2} /></Row>
    <Row label="Error"><ChoiceCardGroup label="How big should files be?" value={[]} options={sizes} error="Choose at least one size." /></Row>
    <Row label="Managed by config"><ChoiceCardGroup label="How big should files be?" value={['high']} options={sizes} managed="profileProviders.directplayprofiles.g1Sizes" /></Row>
    <Row label="Disabled"><ChoiceCardGroup label="How big should files be?" value={['medium']} options={sizes} disabled /></Row>
  </ThemePair>
</Story>
