<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): the page of one rule run, its header and the actions it recorded. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import ListPage from '../lib/components/templates/ListPage/ListPage.svelte';
  import Banner from '../lib/components/molecules/Banner/Banner.svelte';
  import ClassificationCounts from '../lib/components/molecules/ClassificationCounts/ClassificationCounts.svelte';
  import EmptyState from '../lib/components/molecules/EmptyState/EmptyState.svelte';
  import StatusBadge from '../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../lib/components/atoms/Timestamp/Timestamp.svelte';
  import type { Column } from '../lib/components/organisms/DataTable/DataTable.svelte';
  import { actionRows, automationNow, type ActionFixture } from '../lib/storybook/automation-fixtures';

  interface Props { variant?: 'finished' | 'running' | 'interrupted' | 'gone' | 'loading' | 'error' | 'disconnected' }
  let { variant = 'finished' }: Props = $props();

  const at = (min: number) => new Date(automationNow - min * 60_000).toISOString();
  // svelte-ignore state_referenced_locally
  const gone = variant === 'gone';
  // svelte-ignore state_referenced_locally
  const status = variant === 'running' || variant === 'interrupted' ? variant : 'finished';
  const name = gone ? 'stalecleanup (no longer available)' : 'Gives up a torrent proven to have no seeders: removes it, blocklists the release and searches again';
  // svelte-ignore state_referenced_locally
  const rows: ActionFixture[] = gone ? actionRows.filter((a) => !a.ruleKnown) : actionRows.filter((a) => a.runId === 52);
  const columns: Column<ActionFixture>[] = [
    { id: 'candidate', label: 'Candidate', value: (a) => a.candidate, phone: 'title' },
    { id: 'outcome', label: 'Outcome', width: '13rem', value: (a) => a.status, phone: 'hidden' },
    { id: 'reason', label: 'Reason', value: (a) => a.reason, phone: 'meta' },
    { id: 'at', label: 'When', width: '7rem', value: (a) => a.createdAt, phone: 'trailing' },
  ];
  const err = 'lootarr is not answering. Check that the server is running and reachable.';
</script>

{#snippet header()}
  {#if variant !== 'loading' && variant !== 'error'}
    <a class="back" href="#/activity/automation?rule={gone ? 'stalecleanup' : 'deadrelease'}">Automation › {name}</a>
    <div class="facts">
      <StatusBadge family="ruleMode" value="live" size="sm" />
      <StatusBadge family="ruleRun" value={status} size="sm" />
      <span>Started <Timestamp value={at(25)} mode="absolute" /></span>
      {#if status === 'finished'}<span>Finished <Timestamp value={at(24)} mode="absolute" /></span>{/if}
      <ClassificationCounts counts={status === 'finished' ? { acted: 5, deferred: 1 } : { acted: 2 }} />
    </div>
    {#if status === 'interrupted'}
      <Banner tone="warn" icon="alert-triangle" title="This run stopped before it finished">The server restarted during the run. What it recorded stays below; the next run picks up the rest.</Banner>
    {/if}
    {#if variant === 'disconnected'}
      <Banner preset="stale">Live updates stopped at 11:52; what shows here may have changed since. It refreshes when the connection is back.</Banner>
    {/if}
  {/if}
{/snippet}

{#snippet cell(a: ActionFixture, c: Column<ActionFixture>)}
  {#if c.id === 'outcome'}
    <span class="badges"><StatusBadge family="classification" value={a.classification} size="sm" appearance="plain" /><StatusBadge family="actionStatus" value={a.status} size="sm" /></span>
  {:else if c.id === 'at'}<Timestamp value={a.createdAt} now={new Date(automationNow)} />
  {:else}{c.value?.(a)}{/if}
{/snippet}

<Shell path="/activity/automation">
  <ListPage title="Run 52" description={name} banner={header} rows={variant === 'loading' || variant === 'error' ? [] : rows} {columns} rowKey={(a) => String(a.id)} {cell} noun="action"
    loading={variant === 'loading'} error={variant === 'error' ? err : undefined} onretry={() => {}}
    rowActions={() => [{ id: 'why', label: 'Why?', icon: 'help-circle' }]} onaction={() => {}}>
    {#snippet empty()}<EmptyState title="No actions yet" icon="check-circle" level={2}>This run found nothing to act on.</EmptyState>{/snippet}
  </ListPage>
</Shell>

<style>
  .back { font-size: var(--text-sm); color: var(--ink-muted); }
  .facts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); font-size: var(--text-sm); color: var(--ink-muted); }
  .badges { display: inline-flex; gap: var(--space-1); flex-wrap: wrap; }
</style>
