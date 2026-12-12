<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Activity › Automation, the rules tab and the actions tab with evidence, undo and the switch-to-live question. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import ListPage from '../lib/components/templates/ListPage/ListPage.svelte';
  import Tabs from '../lib/components/molecules/Tabs/Tabs.svelte';
  import Banner from '../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../lib/components/molecules/EmptyState/EmptyState.svelte';
  import StatusBadge from '../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../lib/components/atoms/Timestamp/Timestamp.svelte';
  import RuleTable, { type RuleRow } from '../lib/components/organisms/RuleTable/RuleTable.svelte';
  import Drawer from '../lib/components/organisms/Drawer/Drawer.svelte';
  import EvidencePanel from '../lib/components/organisms/EvidencePanel/EvidencePanel.svelte';
  import ConfirmDialog from '../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import type { Column } from '../lib/components/organisms/DataTable/DataTable.svelte';
  import { ToastQueue } from '../lib/toast/toasts.svelte';
  import { lookupStatus } from '../lib/status/vocabulary';
  import { liveConfirm, toEvidence, type Rule, type RuleAction } from '../app/automation';
  import { actionRows, automationNow, deadReleaseRuns, managedRuleRows, ruleRows, type ActionFixture } from '../lib/storybook/automation-fixtures';

  interface Props {
    tab?: 'rules' | 'actions';
    variant?: 'default' | 'managed' | 'loading' | 'error' | 'disconnected' | 'confirm' | 'evidence' | 'refused' | 'empty' | 'filtered';
  }
  let { tab = 'rules', variant = 'default' }: Props = $props();

  // svelte-ignore state_referenced_locally
  let current = $state(tab);
  // svelte-ignore state_referenced_locally
  const rows: RuleRow[] = variant === 'managed' ? managedRuleRows : ruleRows;
  // svelte-ignore state_referenced_locally
  const actions: ActionFixture[] = variant === 'empty' ? [] : variant === 'filtered' ? actionRows.filter((a) => Date.parse(a.createdAt) >= automationNow - 864e5) : actionRows;
  // svelte-ignore state_referenced_locally
  let open = $state<ActionFixture | undefined>(variant === 'evidence' ? actionRows[2] : undefined);
  // svelte-ignore state_referenced_locally
  let confirming = $state<RuleRow | undefined>(variant === 'confirm' ? ruleRows[0] : undefined);
  const toasts = new ToastQueue();
  // svelte-ignore state_referenced_locally
  if (variant === 'refused') toasts.push({ message: 'Not undone', detail: 'The 30-day undo window closed on 2026-05-01.', tone: 'error', duration: 0 });

  const ruleName = (id: string) => rows.find((r) => r.id === id)?.description ?? `${id} (no longer available)`;
  const asRule = (id: string) => rows.find((r) => r.id === id) as unknown as Rule | undefined;
  const columns: Column<ActionFixture>[] = [
    { id: 'rule', label: 'Rule', width: '16rem', value: (a) => ruleName(a.ruleId), phone: 'meta' },
    { id: 'candidate', label: 'Candidate', value: (a) => a.candidate, phone: 'title' },
    { id: 'outcome', label: 'Outcome', width: '13rem', value: (a) => a.status, phone: 'hidden' },
    { id: 'reason', label: 'Reason', value: (a) => a.reason, phone: 'hidden', priority: 2 },
    { id: 'at', label: 'When', width: '7rem', value: (a) => a.createdAt, phone: 'trailing' },
  ];
  const facets = [
    { id: 'rule', label: 'Rule', multiple: false, options: ruleRows.map((r) => ({ value: r.id, label: r.description })) },
    { id: 'classification', label: 'Found', multiple: false, options: ['acted', 'would-act', 'deferred', 'ambiguous'].map((c) => ({ value: c, label: lookupStatus('classification', c)!.label })) },
    { id: 'since', label: 'When', multiple: false, options: [{ value: '24h', label: 'Last 24 hours' }, { value: '7d', label: 'Last 7 days' }] },
  ];
  // svelte-ignore state_referenced_locally
  let filter = $state({ q: '', facets: variant === 'filtered' ? { since: ['24h'] } : {} as Record<string, string[]> });
  const evidence = $derived(open ? toEvidence(open as RuleAction, asRule(open.ruleId)) : undefined);
  const copy = $derived(confirming ? liveConfirm(confirming) : undefined);
  const description = 'Rules that tidy up on their own: what each does, how it runs, and every action it took.';
</script>

{#snippet header()}
  <Tabs label="Automation views" value={current} onchange={(id) => (current = id as 'rules' | 'actions')}
    tabs={[{ id: 'rules', label: 'Rules', count: rows.length }, { id: 'actions', label: 'Actions' }]} />
  {#if variant === 'disconnected'}
    <Banner preset="stale">Live updates stopped at 11:52; what shows here may have changed since. It refreshes when the connection is back.</Banner>
  {/if}
{/snippet}

{#snippet ruleBody()}
  <RuleTable rules={variant === 'loading' ? [] : rows} loading={variant === 'loading'} error={variant === 'error' ? 'lootarr is not answering. Check that the server is running and reachable.' : undefined}
    onretry={() => {}} runs={{ deadrelease: deadReleaseRuns }} expanded={[]} now={automationNow} onmodechange={(r, m) => { if (m === 'live') confirming = r; }} />
{/snippet}

{#snippet cell(a: ActionFixture, c: Column<ActionFixture>)}
  {#if c.id === 'outcome'}
    <span class="badges"><StatusBadge family="classification" value={a.classification} size="sm" appearance="plain" /><StatusBadge family="actionStatus" value={a.status} size="sm" /></span>
  {:else if c.id === 'at'}<Timestamp value={a.createdAt} now={new Date(automationNow)} />
  {:else if c.id === 'candidate'}<span class="mono">{typeof a.evidence?.title === 'string' ? a.evidence.title : a.candidate}</span>
  {:else}{c.value?.(a)}{/if}
{/snippet}

<Shell path="/activity/automation" {toasts}>
  {#if current === 'rules'}
    <ListPage title="Automation" {description} banner={header} body={ruleBody} rows={[]} columns={[]} rowKey={(r: never) => r} />
  {:else}
    <ListPage title="Automation" {description} banner={header} {facets} bind:filter rows={actions} {columns} rowKey={(a) => String(a.id)} {cell} noun="action"
      loading={variant === 'loading'} error={variant === 'error' ? 'lootarr is not answering. Check that the server is running and reachable.' : undefined}
      onopen={(a) => (open = a)} rowActions={(a) => [{ id: 'why', label: 'Why?', icon: 'help-circle' }, ...(a.undoAvailable ? [{ id: 'undo', label: 'Undo', icon: 'undo' as const }] : [])]}
      onaction={(_, a) => (open = a)}>
      {#snippet empty()}<EmptyState title="No actions yet" icon="check-circle" level={2}>Rules record every candidate they find here, in dry run too.</EmptyState>{/snippet}
    </ListPage>
  {/if}
  <Drawer open={!!open} title={open ? ruleName(open.ruleId) : ''} subtitle={open?.candidate} onclose={() => (open = undefined)}>
    {#if evidence}<EvidencePanel {evidence} facts={evidence.facts} now={automationNow} onundo={open?.undoAvailable ? () => {} : undefined} />{/if}
  </Drawer>
  {#if copy}
    <ConfirmDialog open title={copy.title} consequences={copy.body} undoable="You can switch it back at any time." confirmLabel={copy.confirm} cancelLabel={copy.cancel}
      variant="primary" onconfirm={() => (confirming = undefined)} oncancel={() => (confirming = undefined)} />
  {/if}
</Shell>

<style>
  .badges { display: inline-flex; gap: var(--space-1); flex-wrap: wrap; }
  .mono { font-family: var(--font-mono); font-size: var(--text-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; display: block; }
</style>
