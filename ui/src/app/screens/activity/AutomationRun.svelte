<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  One rule run: which rule, in what mode, when it started and finished (or that it stopped
  halfway), what it found, and every action it recorded with its evidence.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import ClassificationCounts from '../../../lib/components/molecules/ClassificationCounts/ClassificationCounts.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import type { ScreenProps } from '../../screen';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import ActionLog from './ActionLog.svelte';
  import { RULE_EVENTS, loadRules, loadRun } from '../../automation';

  let { params = {} }: ScreenProps = $props();
  const { api, live } = app();
  const id = $derived(Number(params.id));

  const run = new Resource((s) => loadRun(api, id, s));
  const rules = new Resource((s) => loadRules(api, s));
  onMount(() => {
    void run.load();
    void rules.load();
    return refetchOn(live, RULE_EVENTS, () => void run.load(true), 400);
  });
  const name = $derived(run.data?.rule?.description ?? `${run.data?.ruleId ?? 'Rule'} (no longer available)`);
</script>

{#snippet header()}
  {#if run.data}
    {@const r = run.data}
    <a class="back" href="#/activity/automation?rule={r.ruleId}">Automation › {name}</a>
    <div class="facts">
      <StatusBadge family="ruleMode" value={r.mode} size="sm" />
      <StatusBadge family="ruleRun" value={r.status} size="sm" />
      <span>Started <Timestamp value={r.startedAt} mode="absolute" /></span>
      {#if r.finishedAt}<span>Finished <Timestamp value={r.finishedAt} mode="absolute" /></span>{/if}
      <ClassificationCounts counts={r.counts} />
    </div>
    {#if r.status === 'interrupted'}
      <Banner tone="warn" icon="alert-triangle" title="This run stopped before it finished">The server restarted during the run. What it recorded stays below; the next run picks up the rest.</Banner>
    {/if}
  {/if}
{/snippet}

{#if run.error && !run.data}
  <ErrorState title="Couldn't load the run" code={run.error.label} onretry={run.retry} level={2}>{run.error.message}</ErrorState>
{:else}
  <ActionLog title="Run {id}" description={run.data ? name : undefined} banner={header} rules={rules.data?.items ?? []} query={() => ({ run: id })}
    emptyText="This run found nothing to act on." />
{/if}

<style>
  .back { font-size: var(--text-sm); color: var(--ink-muted); }
  .facts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); font-size: var(--text-sm); color: var(--ink-muted); }
</style>
