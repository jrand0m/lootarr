<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Activity › Automation: every rule with what it does, its mode and where that comes from, and
  what it did lately (Rules); every action the rules took or would take, with its evidence and
  Undo while that is possible (Actions). Tab and filters live in the URL; events keep both
  current, nothing polls.
-->
<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import Tabs from '../../../lib/components/molecules/Tabs/Tabs.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import RuleTable, { type RuleRunRow } from '../../../lib/components/organisms/RuleTable/RuleTable.svelte';
  import RuleConfirm from './RuleConfirm.svelte';
  import ActionLog from './ActionLog.svelte';
  import type { FilterFacet, FilterState } from '../../../lib/filters/url';
  import { lookupStatus } from '../../../lib/status/vocabulary';
  import { currentRoute, replaceParams } from '../../../lib/route/hash';
  import { app } from '../../context.svelte';
  import { refetchOn } from '../../live.svelte';
  import { toApiError } from '../../api/client';
  import {
    RULE_EVENTS, actionQuery, automationParams, classifications, actionStatuses, filtersOf, loadRuns, tabOf, toRunRow, type ActionFilters, type Tab,
  } from '../../automation';
  import { RuleControls } from '../../rulecontrols.svelte';

  interface Props { now?: () => number }
  let { now = Date.now }: Props = $props();
  const { api, live, toasts } = app();

  const route = currentRoute();
  let tab = $state<Tab>(tabOf(route.params));
  const initial = filtersOf(route.params);
  let filter = $state<FilterState>({ q: '', facets: Object.fromEntries(Object.entries(initial).map(([k, v]) => [k, [v]])) });
  const filters = $derived<ActionFilters>({
    rule: filter.facets.rule?.[0], classification: filter.facets.classification?.[0], status: filter.facets.status?.[0], since: filter.facets.since?.[0],
  });
  $effect(() => replaceParams(automationParams(tab, filters)));

  // Rules
  const controls = new RuleControls(api, toasts);
  const rules = controls.rules;
  const ruleList = $derived(controls.list);
  const rows = $derived(controls.rows);
  const ruleOf = controls.ruleOf;
  let runs = $state<Record<string, RuleRunRow[] | undefined>>({});
  let expanded = $state<string[]>([]);

  async function loadRunsOf(id: string) {
    try {
      runs[id] = (await loadRuns(api, id)).items.map(toRunRow);
    } catch (err) {
      runs[id] = [];
      toasts.push({ message: 'Couldn’t load the runs', detail: toApiError(err).message, tone: 'error' });
    }
  }

  onMount(() => {
    void rules.load();
    const offRules = refetchOn(live, RULE_EVENTS, () => {
      void rules.load(true);
      for (const id of untrack(() => expanded)) void loadRunsOf(id);
    }, 400);
    return offRules;
  });

  const description = 'Rules that tidy up on their own: what each does, how it runs, and every action it took.';
  const facets = $derived<FilterFacet[]>([
    { id: 'rule', label: 'Rule', multiple: false, options: [...ruleList.map((r) => ({ value: r.id, label: r.description })),
      ...(initial.rule && !ruleOf(initial.rule) ? [{ value: initial.rule, label: initial.rule }] : [])] },
    { id: 'classification', label: 'Found', multiple: false, options: classifications.map((c) => ({ value: c, label: lookupStatus('classification', c)!.label })) },
    { id: 'status', label: 'Status', multiple: false, options: actionStatuses.map((s) => ({ value: s, label: lookupStatus('actionStatus', s)!.label })) },
    { id: 'since', label: 'When', multiple: false, options: [{ value: '24h', label: 'Last 24 hours' }, { value: '7d', label: 'Last 7 days' }] },
  ]);
  const offlineAt = $derived(live.offlineSince ? new Date(live.offlineSince).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false }) : '');
  const switchTab = (id: string) => { tab = id as Tab; };
</script>

{#snippet header()}
  <Tabs label="Automation views" value={tab} onchange={switchTab}
    tabs={[{ id: 'rules', label: 'Rules', count: rows.length || undefined }, { id: 'actions', label: 'Actions' }]} />
  {#if live.connection === 'offline'}
    <Banner preset="stale">Live updates stopped at {offlineAt}; what shows here may have changed since. It refreshes when the connection is back.</Banner>
  {/if}
{/snippet}

{#snippet ruleBody()}
  <RuleTable rules={rows} loading={rules.loading && !rules.data} error={rules.error?.message} onretry={rules.retry} busy={controls.busy} {runs} bind:expanded
    onmodechange={controls.change} onmodereset={controls.reset} onrun={controls.runNow} onexpand={(r) => loadRunsOf(r.id)} />
{/snippet}

{#if tab === 'rules'}
  <ListPage title="Automation" {description} banner={header} body={ruleBody} rows={[]} columns={[]} rowKey={(r: never) => r} />
{:else}
  <ActionLog title="Automation" {description} banner={header} rules={ruleList} query={() => actionQuery(filters, now())} {facets} bind:filter {now} />
{/if}

<RuleConfirm {controls} />
