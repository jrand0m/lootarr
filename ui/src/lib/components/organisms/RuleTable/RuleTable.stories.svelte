<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import RuleTable from './RuleTable.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import { ruleRows, managedRuleRows, offRuleRows, deadReleaseRuns, automationNow } from '../../../storybook/automation-fixtures';

  const { Story } = defineMeta({
    title: 'Organisms/RuleTable',
    component: RuleTable,
    tags: ['autodocs'],
    args: { rules: ruleRows, now: automationNow },
  });
</script>

<Story name="Rules" asChild>
  <ThemePair><RuleTable rules={ruleRows} now={automationNow} /></ThemePair>
</Story>

<Story name="Managed rule" asChild>
  <ThemePair><RuleTable rules={managedRuleRows} now={automationNow} /></ThemePair>
</Story>

<Story name="Off rule" asChild>
  <ThemePair><RuleTable rules={offRuleRows} now={automationNow} /></ThemePair>
</Story>

<Story name="Event rule" asChild>
  <ThemePair><RuleTable rules={ruleRows.filter((r) => r.trigger)} now={automationNow} /></ThemePair>
</Story>

<Story name="Runs expanded" asChild>
  <ThemePair><RuleTable rules={ruleRows} runs={{ deadrelease: deadReleaseRuns }} expanded={['deadrelease']} now={automationNow} /></ThemePair>
</Story>

<Story name="Loading" asChild>
  <ThemePair><RuleTable rules={[]} loading /></ThemePair>
</Story>

<Story name="Compact" asChild>
  <ThemePair><RuleTable rules={managedRuleRows} compact now={automationNow} /></ThemePair>
</Story>
