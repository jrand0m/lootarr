<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import RuleModeControl from './RuleModeControl.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const managed = { key: 'automation.rules.deadrelease.mode', kind: 'file', file: '/config/lootarr.yml' };
  const { Story } = defineMeta({
    title: 'Molecules/RuleModeControl',
    component: RuleModeControl,
    tags: ['autodocs'],
    args: { ruleId: 'deadrelease', mode: 'dry-run', source: 'default' },
  });
</script>

<Story name="Default" asChild>
  <ThemePair><Row label="the rule's own mode"><RuleModeControl ruleId="deadrelease" mode="dry-run" source="default" /></Row></ThemePair>
</Story>

<Story name="Set here" asChild>
  <ThemePair>
    <Row label="chosen on this screen"><RuleModeControl ruleId="deadrelease" mode="live" source="stored" stored={{ mode: 'live', used: true }} /></Row>
  </ThemePair>
</Story>

<Story name="Managed" asChild>
  <ThemePair><Row label="locked by the config"><RuleModeControl ruleId="deadrelease" mode="live" source="config" {managed} /></Row></ThemePair>
</Story>

<Story name="Stored but unused" asChild>
  <ThemePair>
    <Row label="the config wins"><RuleModeControl ruleId="deadrelease" mode="live" source="config" {managed} stored={{ mode: 'off', used: false }} /></Row>
  </ThemePair>
</Story>

<Story name="Set by migration" asChild>
  <ThemePair><Row label="every rule set by a migration"><RuleModeControl ruleId="recyclepurge" mode="off" source="stored-all" /></Row></ThemePair>
</Story>

<Story name="Busy" asChild>
  <ThemePair><Row label="saving a change"><RuleModeControl ruleId="deadrelease" mode="dry-run" source="default" busy /></Row></ThemePair>
</Story>
