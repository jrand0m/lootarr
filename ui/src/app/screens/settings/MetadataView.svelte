<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Settings › Metadata: the providers lootarr reads titles, artwork and ids from, from the config
  file and the web UI with their health. A row opens its detail in a drawer: facts, settings,
  Test and Edit. Presentational: data and actions come in as props.
-->
<script lang="ts">
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import CheckResults from '../../../lib/components/molecules/CheckResults/CheckResults.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import PropertyList, { type Property } from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import type { Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import Drawer from '../../../lib/components/organisms/Drawer/Drawer.svelte';
  import SchemaForm from '../../../lib/components/organisms/SchemaForm/SchemaForm.svelte';
  import SettingsPage from '../../../lib/components/templates/SettingsPage/SettingsPage.svelte';
  import type { IntegrationRow, IntegrationTest, PluginManifest } from '../../api/types';
  import IntegrationEditor from './IntegrationEditor.svelte';
  import { testChecks } from './indexers';
  import type { SectionActions } from './integration-actions';
  import { editView, rowStatus } from './integrations';
  import { changeHow, settingsSections, talliesOf } from './sections';
  import SectionList from './SectionList.svelte';

  interface Props {
    rows: IntegrationRow[];
    manifests: PluginManifest[];
    calls: SectionActions;
    /** The key whose detail is open. */
    current?: string;
    onopen: (row: IntegrationRow) => void;
    onclose: () => void;
    loading?: boolean;
    error?: { message: string; label: string };
    onretry?: () => void;
    now?: Date;
    initialAdd?: string;
  }
  let { rows, manifests, calls, current, onopen, onclose, loading, error, onretry, now, initialAdd }: Props = $props();

  let adding = $state(false);
  let editing = $state(false);
  let tested = $state<{ key: string; result?: IntegrationTest }>();

  const open = $derived(rows.find((r) => r.key === current));
  const manifest = $derived(open ? manifests.find((m) => m.id === open.plugin) : undefined);
  const form = $derived(open && manifest ? editView(open, manifest) : undefined);
  const locked = $derived(open?.source === 'config');
  const extra: Column<IntegrationRow>[] = [
    { id: 'lastOk', label: 'Last OK', width: '8rem', value: (r) => r.health?.lastOkAt ?? '', phone: 'hidden', priority: -1 },
  ];
  const facts = $derived<Property[]>(open ? [
    { key: 'status', label: 'Status', value: rowStatus(open) ?? 'Not checked yet', custom: true },
    { key: 'type', label: 'Type', value: open.pluginName },
    { key: 'source', label: 'Source', value: locked ? 'Config' : 'Web UI', managed: locked ? (open.managedBy ?? true) : undefined },
  ] : []);

  async function test(key: string) {
    tested = { key };
    tested = { key, result: await calls.ontest('metadata', key) };
  }
</script>

{#snippet extraCell(r: IntegrationRow, c: Column<IntegrationRow>)}
  {#if c.id === 'lastOk' && r.health?.lastOkAt}<Timestamp value={r.health.lastOkAt} {now} />{:else}<span class="muted">—</span>{/if}
{/snippet}

{#snippet value(p: Property)}
  {#if p.key === 'status' && open}
    <StatusBadge family="health" value={rowStatus(open) ?? 'unknown'} size="sm" appearance="plain" detail={open.problem ?? open.health?.lastErrorMessage} />
  {/if}
{/snippet}

<SettingsPage sections={settingsSections(undefined, talliesOf(rows))} current="metadata" title="Metadata"
  description="Where lootarr reads titles, artwork and ids. Providers from the config file are locked; add more here.">
  {#snippet actions()}<Button variant="primary" icon="plus" onclick={() => (adding = true)}>Add metadata provider</Button>{/snippet}
  <SectionList section="metadata" noun="metadata provider" label="Metadata providers" {rows} {manifests} {calls} {extra} {extraCell}
    {loading} {error} {onretry} {onopen} {current} bind:adding {initialAdd}
    consequences={['lootarr stops reading metadata from this provider.', 'Titles and artwork already read stay.']}>
    {#snippet empty()}
      <EmptyState title="No metadata providers yet" icon="info" level={2}>lootarr uses its built-in providers. Add one to read from another source or your own mirror.</EmptyState>
    {/snippet}
  </SectionList>
</SettingsPage>

<Drawer open={!!open} title={open?.name ?? ''} subtitle={open ? `${open.pluginName} · ${locked ? 'from the config file' : 'added here'}` : undefined} onclose={onclose}>
  {#if open}
    <div class="detail">
      {#if locked}<Banner preset="managed" title="Managed by config">{changeHow(open.managedBy?.kind, open.managedBy?.file)}</Banner>{/if}
      {#if open.problem}<Banner tone="error" title="This provider no longer loads">{open.problem}</Banner>{/if}
      <PropertyList items={facts} {value} label="Provider facts" />
      <div class="row">
        <Button icon="bolt" onclick={() => void test(open.key)}>Test</Button>
        {#if open.editable}<Button icon="pencil" onclick={() => (editing = true)}>Edit</Button>{/if}
      </div>
      {#if tested?.key === open.key}
        <CheckResults title="Test" keepOrder checks={tested.result ? testChecks(tested.result) : [{ id: 'connect', name: 'Connection and sign-in', status: 'running' }]} />
      {/if}
      {#if form}
        {#key `${open.key}/${open.source}`}
          <SchemaForm schema={form.schema} values={form.values} meta={form.meta} label="{open.name} settings" readonly managedBanner={false} />
        {/key}
      {/if}
    </div>
  {/if}
</Drawer>

{#if editing && open}
  <IntegrationEditor open section="metadata" noun="metadata provider" {manifests} {rows} row={open}
    onsave={(input) => calls.onsave('metadata', input, open!.key)} onclose={() => (editing = false)} />
{/if}

<style>
  .muted { color: var(--ink-muted); }
  .detail { display: grid; gap: var(--space-4); min-width: 0; }
  .row { display: flex; gap: var(--space-2); flex-wrap: wrap; }
</style>
