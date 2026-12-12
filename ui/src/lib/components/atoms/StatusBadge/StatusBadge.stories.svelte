<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import StatusBadge from './StatusBadge.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import { vocabulary, type StatusFamily } from '../../../status/vocabulary';

  const families = Object.keys(vocabulary) as StatusFamily[];
  const { Story } = defineMeta({
    title: 'Atoms/StatusBadge',
    component: StatusBadge,
    tags: ['autodocs'],
    args: { family: 'download', value: 'stalled', size: 'md', appearance: 'tint' },
    argTypes: { family: { control: 'select', options: families }, appearance: { control: 'inline-radio', options: ['tint', 'plain'] } },
  });
</script>

<Story name="Playground" />

<Story name="Full vocabulary" asChild>
  <ThemePair>
    {#each families as family (family)}
      <Row label={family}>
        {#each Object.keys(vocabulary[family]) as value (value)}<StatusBadge {family} {value} />{/each}
      </Row>
    {/each}
  </ThemePair>
</Story>

<Story name="Kind modes with tooltips" asChild>
  <ThemePair>
    <Row label="hover for the meaning">
      {#each Object.keys(vocabulary.kindMode) as value (value)}<StatusBadge family="kindMode" {value} />{/each}
    </Row>
  </ThemePair>
</Story>

<Story name="Action status" asChild>
  <ThemePair>
    <Row label="what happened to a candidate">
      {#each Object.keys(vocabulary.actionStatus) as value (value)}<StatusBadge family="actionStatus" {value} />{/each}
    </Row>
  </ThemePair>
</Story>

<Story name="Mode source" asChild>
  <ThemePair>
    <Row label="where a rule's mode comes from">
      {#each Object.keys(vocabulary.modeSource) as value (value)}<StatusBadge family="modeSource" {value} />{/each}
    </Row>
  </ThemePair>
</Story>

<Story name="Health: waiting out a rate limit" asChild>
  <ThemePair>
    <Row label="rate limited, wait honoured"><StatusBadge family="health" value="backed_off" /><StatusBadge family="health" value="backed_off" size="sm" detail="until 14:05" /></Row>
    <Row label="next to a failure"><StatusBadge family="health" value="failing" detail="unreachable" /></Row>
  </ThemePair>
</Story>

<Story name="Sizes, plain, detail" asChild>
  <ThemePair>
    <Row label="sm / md"><StatusBadge family="health" value="failing" size="sm" /><StatusBadge family="health" value="failing" /></Row>
    <Row label="plain (dense table cells)"><StatusBadge family="download" value="downloading" appearance="plain" /><StatusBadge family="download" value="import-blocked" appearance="plain" /></Row>
    <Row label="with detail"><StatusBadge family="health" value="failing" detail="timeout" /><StatusBadge family="importOutcome" value="partial" detail="12 of 13" /></Row>
    <Row label="long label truncates"><span style="max-width: 9rem; display: inline-flex"><StatusBadge family="migration" value="managed" /></span></Row>
  </ThemePair>
</Story>
