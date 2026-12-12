<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  The table of one settings section's objects: name, type, health, where it comes from (a lock
  for config objects) and the on switch, plus the columns the section adds. Row actions test,
  open and delete; config objects and read-only sections only open.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import ManagedValue from '../../../lib/components/atoms/ManagedValue/ManagedValue.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Switch from '../../../lib/components/atoms/Switch/Switch.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import DataTable, { type Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import type { ActionItem } from '../../../lib/components/molecules/ActionMenu/ActionMenu.svelte';
  import type { IntegrationRow } from '../../api/types';
  import { rowStatus } from './integrations';

  interface Props {
    rows: IntegrationRow[];
    label: string;
    noun: string;
    /** Section columns, shown after the health. */
    extra?: Column<IntegrationRow>[];
    /** Renders a section column's cell; plain text from its value otherwise. */
    extraCell?: Snippet<[IntegrationRow, Column<IntegrationRow>]>;
    loading?: boolean;
    error?: { message: string; label: string };
    onretry?: () => void;
    onopen: (row: IntegrationRow) => void;
    ontest?: (row: IntegrationRow) => void;
    ondelete?: (row: IntegrationRow) => void;
    ontoggle?: (row: IntegrationRow, on: boolean) => void;
    current?: string;
    empty?: Snippet;
  }
  let { rows, label, noun, extra = [], extraCell, loading = false, error, onretry, onopen, ontest, ondelete, ontoggle, current, empty }: Props = $props();

  const columns = $derived<Column<IntegrationRow>[]>([
    { id: 'name', label: 'Name', value: (r) => r.name, phone: 'title' },
    { id: 'plugin', label: 'Type', width: '9rem', value: (r) => r.pluginName, phone: 'meta' },
    { id: 'status', label: 'Status', width: '9rem', value: (r) => rowStatus(r) ?? '', phone: 'trailing' },
    ...extra,
    { id: 'source', label: 'Source', width: '8rem', value: (r) => r.source, phone: 'hidden', priority: -1 },
    ...(ontoggle ? [{ id: 'enabled', label: 'Enabled', width: '6rem', value: (r: IntegrationRow) => (r.enabled ? 'on' : 'off'), phone: 'hidden' as const }] : []),
  ]);

  function rowActions(r: IntegrationRow): ActionItem[] {
    const items: ActionItem[] = [];
    if (ontest && !r.problem) items.push({ id: 'test', label: 'Test', icon: 'bolt' });
    items.push({ id: 'open', label: r.editable ? 'Edit' : 'View', icon: r.editable ? 'pencil' : 'eye' });
    if (ondelete) items.push({ id: 'delete', label: 'Delete…', icon: 'trash', danger: true, disabled: !r.editable, group: 'danger' });
    return items;
  }
  function onaction(id: string, r: IntegrationRow) {
    if (id === 'test') ontest?.(r);
    else if (id === 'open') onopen(r);
    else if (id === 'delete') ondelete?.(r);
  }
  const shownSource = (r: IntegrationRow) => r.managedBy ?? { key: `${r.section}.${r.key}` };
</script>

{#snippet cell(r: IntegrationRow, c: Column<IntegrationRow>)}
  {#if c.id === 'name'}<button type="button" class="name" onclick={() => onopen(r)}>{r.name}</button>{#if r.name !== r.key}<span class="key">{r.key}</span>{/if}
  {:else if c.id === 'status'}
    {#if r.problem}<StatusBadge family="health" value="failing" size="sm" appearance="plain" detail={r.problem} />
    {:else if rowStatus(r)}<StatusBadge family="health" value={rowStatus(r)} size="sm" appearance="plain" detail={r.health?.lastErrorMessage} />
    {:else}<span class="muted">Not checked yet</span>{/if}
  {:else if c.id === 'source'}{#if r.source === 'config'}<ManagedValue value="Config" managed={shownSource(r)} />{:else}<span class="muted">Web UI</span>{/if}
  {:else if c.id === 'enabled'}<Switch checked={r.enabled} label="Enable {r.name}" hideLabel disabled={!r.editable} onchange={(on) => ontoggle?.(r, on)} />
  {:else if extraCell}{@render extraCell(r, c)}
  {:else}{c.value?.(r)}{/if}
{/snippet}

<!-- The error sits right under the page title, so its heading is one level below it. -->
{#if error && !loading}
  <ErrorState title="Couldn't load the {noun}s" code={error.label} {onretry} level={2}>{error.message}</ErrorState>
{:else}
  <DataTable {rows} {columns} rowKey={(r) => `${r.section}.${r.key}`} {label} {noun} {cell} height="auto" {current}
    {loading} onopen={onopen} {rowActions} {onaction} {empty} />
{/if}

<style>
  .muted { color: var(--ink-muted); }
  .name { all: unset; cursor: pointer; color: var(--ink); font-weight: var(--weight-medium); }
  .name:hover { text-decoration: underline; }
  .name:focus-visible { outline: var(--focus-w) solid var(--focus-ring); outline-offset: var(--focus-offset); }
  .key { margin-inline-start: var(--space-2); color: var(--ink-muted); font-family: var(--font-mono); font-size: var(--text-sm); }
</style>
