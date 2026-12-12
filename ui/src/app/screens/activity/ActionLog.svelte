<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  The rule actions of one query as a list page: outcome and reason per row, the evidence in a
  drawer, Undo from the row, the drawer or the `u` key while the window is open. New actions and
  undos arrive by event; the list refetches quietly, it never polls.
-->
<script lang="ts">
  import { onMount, untrack, type Snippet } from 'svelte';
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import Drawer from '../../../lib/components/organisms/Drawer/Drawer.svelte';
  import EvidencePanel from '../../../lib/components/organisms/EvidencePanel/EvidencePanel.svelte';
  import type { Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import type { FilterFacet, FilterState } from '../../../lib/filters/url';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { toApiError } from '../../api/client';
  import { ACTION_EVENTS, downloadHref, itemHref, loadActions, toEvidence, type Rule, type RuleAction } from '../../automation';

  type Query = Record<string, string | number | undefined>;
  interface Props {
    title: string;
    description?: string;
    banner?: Snippet;
    /** The rules as listed now; actions of a rule not among them are read-only. */
    rules: Rule[];
    /** The server query; called again on every load so relative ranges count from then. */
    query: () => Query;
    facets?: FilterFacet[];
    filter?: FilterState;
    emptyText?: string;
    /** The clock, fixed in stories and tests. */
    now?: () => number;
  }
  let { title, description, banner, rules, query, facets = [], filter = $bindable({ q: '', facets: {} }), emptyText = 'Rules record every candidate they find here, in dry run too.', now = Date.now }: Props = $props();
  const { api, live, toasts } = app();

  let actions = $state<RuleAction[]>([]);
  let cursor = $state<string | undefined>();
  let loadingMore = $state(false);
  let open = $state<RuleAction | undefined>();
  const first = new Resource(async (s) => {
    const p = await loadActions(api, untrack(query), undefined, s);
    actions = p.items;
    cursor = p.nextCursor;
    return p;
  });
  async function more() {
    if (!cursor || loadingMore) return;
    loadingMore = true;
    try {
      const p = await loadActions(api, query(), cursor);
      actions = [...actions, ...p.items];
      cursor = p.nextCursor;
    } catch (err) {
      toasts.push({ message: 'Couldn’t load more actions', detail: toApiError(err).message, tone: 'error' });
    } finally {
      loadingMore = false;
    }
  }
  // Reload whenever the query changes (the filters live in it).
  $effect(() => {
    void JSON.stringify(query());
    void first.load();
  });
  onMount(() => refetchOn(live, ACTION_EVENTS, () => void first.load(true), 400));

  const ruleOf = (id: string) => rules.find((r) => r.id === id);
  const ruleName = (id: string) => ruleOf(id)?.description ?? `${id} (no longer available)`;
  const canUndo = (a: RuleAction) => a.undoAvailable && a.ruleKnown;

  async function undo(a: RuleAction) {
    try {
      const done = await api.post<RuleAction>(`rules/actions/${a.id}/undo`);
      actions = actions.map((x) => (x.id === a.id ? done : x));
      if (open?.id === a.id) open = done;
      toasts.push({ message: `Undone: ${ruleName(a.ruleId)}`, detail: a.candidate, tone: 'ok' });
    } catch (err) {
      toasts.push({ message: 'Not undone', detail: toApiError(err).message, tone: 'error' });
    }
  }

  // `u` on a focused row undoes its action.
  function onkeydown(e: KeyboardEvent) {
    if (e.key !== 'u' || e.ctrlKey || e.metaKey || e.altKey) return;
    const row = (e.target as HTMLElement).closest<HTMLElement>('[data-index]');
    const a = row && row === e.target ? actions[Number(row.dataset.index)] : undefined;
    if (!a || !canUndo(a)) return;
    e.preventDefault();
    void undo(a);
  }

  const columns: Column<RuleAction>[] = [
    { id: 'rule', label: 'Rule', width: '16rem', value: (a) => ruleName(a.ruleId), phone: 'meta' },
    { id: 'candidate', label: 'Candidate', value: (a) => a.candidate, phone: 'title' },
    { id: 'outcome', label: 'Outcome', width: '13rem', value: (a) => a.status, phone: 'hidden' },
    { id: 'reason', label: 'Reason', value: (a) => a.reason, phone: 'hidden', priority: 2 },
    { id: 'at', label: 'When', width: '7rem', value: (a) => a.createdAt, phone: 'trailing' },
  ];
  const candidateHref = (a: RuleAction) => (a.links.download ? downloadHref(a.links.download) : a.links.item ? itemHref(a.links.item) : undefined);
  const candidateText = (a: RuleAction) => (typeof a.evidence?.title === 'string' ? a.evidence.title : a.candidate);
  const evidence = $derived(open ? toEvidence(open, ruleOf(open.ruleId)) : undefined);
</script>

{#snippet cell(a: RuleAction, c: Column<RuleAction>)}
  {#if c.id === 'candidate'}
    {@const href = candidateHref(a)}
    {#if href}<a class="mono" {href} title={a.candidate}>{candidateText(a)}</a>{:else}<span class="mono" title={a.candidate}>{candidateText(a)}</span>{/if}
  {:else if c.id === 'outcome'}
    <span class="badges"><StatusBadge family="classification" value={a.classification} size="sm" appearance="plain" />
      <StatusBadge family="actionStatus" value={a.status} size="sm" /></span>
  {:else if c.id === 'at'}<Timestamp value={a.createdAt} />
  {:else}{c.value?.(a)}{/if}
{/snippet}

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div {onkeydown}>
  <ListPage {title} {description} {banner} {facets} bind:filter rows={actions} {columns} rowKey={(a) => String(a.id)} {cell}
    noun="action" loading={first.loading && !first.data} error={first.error?.message} errorCode={first.error?.label} onretry={first.retry}
    hasMore={!!cursor} {loadingMore} onloadmore={more} onopen={(a) => (open = a)}
    rowActions={(a) => [{ id: 'why', label: 'Why?', icon: 'help-circle' }, ...(canUndo(a) ? [{ id: 'undo', label: 'Undo', icon: 'undo' as const }] : [])]}
    onaction={(id, a) => (id === 'undo' ? undo(a) : (open = a))}>
    {#snippet empty()}<EmptyState title="No actions yet" icon="check-circle" level={2}>{emptyText}</EmptyState>{/snippet}
  </ListPage>
</div>

<Drawer open={!!open} title={open ? ruleName(open.ruleId) : ''} subtitle={open?.candidate} onclose={() => (open = undefined)}>
  {#if open && evidence}
    {@const a = open}
    <EvidencePanel {evidence} facts={evidence.facts} now={now()} onundo={canUndo(a) ? () => undo(a) : undefined} />
  {/if}
</Drawer>

<style>
  .mono { font-family: var(--font-mono); font-size: var(--text-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; display: block; color: var(--ink); }
  .badges { display: inline-flex; gap: var(--space-1); flex-wrap: wrap; }
</style>
