<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  One section's objects with everything done from the list: the table, test results, the add
  and edit dialog (test before save, "Save anyway"), switching on and off, and delete with its
  confirmation (refused while downloads still use a client).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import CheckResults from '../../../lib/components/molecules/CheckResults/CheckResults.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import type { Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import type { IntegrationRow, IntegrationSection, IntegrationTest, PluginManifest } from '../../api/types';
  import IntegrationEditor from './IntegrationEditor.svelte';
  import IntegrationTable from './IntegrationTable.svelte';
  import { testChecks } from './indexers';
  import type { SectionActions } from './integration-actions';
  import { inUseText } from './integrations';

  interface Props {
    section: IntegrationSection;
    noun: string;
    label: string;
    rows: IntegrationRow[];
    manifests: PluginManifest[];
    calls: SectionActions;
    extra?: Column<IntegrationRow>[];
    extraCell?: Snippet<[IntegrationRow, Column<IntegrationRow>]>;
    loading?: boolean;
    error?: { message: string; label: string };
    onretry?: () => void;
    /** Opens a row's page; without it a row opens in the edit dialog. */
    onopen?: (row: IntegrationRow) => void;
    /** The section's consequences of a delete, in order. */
    consequences: string[];
    current?: string;
    empty?: Snippet;
    /** The add dialog is open. */
    adding?: boolean;
    /** Story states. */
    initialAdd?: string;
    initialEdit?: string;
    initialTest?: { key: string; result: IntegrationTest };
  }
  let {
    section, noun, label, rows, manifests, calls, extra, extraCell, loading, error, onretry, onopen, consequences, current, empty,
    adding = $bindable(false), initialAdd, initialEdit, initialTest,
  }: Props = $props();

  // svelte-ignore state_referenced_locally
  let editing = $state<string | undefined>(initialEdit);
  // svelte-ignore state_referenced_locally
  let tested = $state<{ key: string; result?: IntegrationTest } | undefined>(initialTest);
  let deleting = $state<IntegrationRow>();
  let refusal = $state<string>();
  let busy = $state(false);
  // svelte-ignore state_referenced_locally
  if (initialAdd !== undefined) adding = true;

  const editRow = $derived(rows.find((r) => r.key === editing));
  const nameOf = (key: string) => rows.find((r) => r.key === key)?.name ?? key;

  async function runTest(r: IntegrationRow) {
    tested = { key: r.key };
    tested = { key: r.key, result: await calls.ontest(section, r.key) };
  }

  async function toggle(r: IntegrationRow, on: boolean) {
    const res = await calls.onsave(section, { enabled: on }, r.key);
    if (res?.test) tested = { key: r.key, result: res.test };
  }

  async function confirmDelete() {
    if (!deleting) return;
    busy = true;
    try {
      const res = await calls.ondelete(section, deleting.key);
      refusal = res ? (res.downloads ? inUseText(res.downloads) : res.message) : undefined;
      deleting = undefined;
    } finally {
      busy = false;
    }
  }
</script>

<div class="list">
  {#if refusal}
    <Banner tone="warn" title="Not deleted">{refusal}</Banner>
  {/if}
  {#if tested}
    <div class="tested">
      <CheckResults title="Test of {nameOf(tested.key)}" keepOrder
        checks={tested.result ? testChecks(tested.result) : [{ id: 'connect', name: 'Connection and sign-in', status: 'running' }]}
        onrerun={() => { const r = rows.find((x) => x.key === tested?.key); if (r) void runTest(r); }} />
      <Button size="sm" variant="ghost" onclick={() => (tested = undefined)}>Close results</Button>
    </div>
  {/if}
  <IntegrationTable {rows} {label} {noun} {extra} {extraCell} {loading} {error} {onretry} {current} {empty}
    onopen={(r) => (onopen ? onopen(r) : (editing = r.key))}
    ontest={(r) => void runTest(r)} ondelete={(r) => { refusal = undefined; deleting = r; }}
    ontoggle={(r, on) => void toggle(r, on)} />
</div>

{#if adding}
  <IntegrationEditor open {section} {noun} {manifests} {rows} initialPlugin={initialAdd}
    onsave={(input) => calls.onsave(section, input)} onclose={() => (adding = false)} />
{/if}
{#if editRow}
  <IntegrationEditor open {section} {noun} {manifests} {rows} row={editRow}
    onsave={(input) => calls.onsave(section, input, editRow!.key)} onclose={() => (editing = undefined)} />
{/if}

<ConfirmDialog open={!!deleting} title="Delete {deleting?.name ?? ''}?" confirmLabel="Delete {noun}" loading={busy} undoable={false}
  {consequences} onconfirm={() => void confirmDelete()} oncancel={() => (deleting = undefined)} />

<style>
  .list { display: grid; gap: var(--space-3); min-width: 0; }
  .tested { display: grid; gap: var(--space-2); justify-items: start; }
</style>
