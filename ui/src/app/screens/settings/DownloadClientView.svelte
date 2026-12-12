<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Settings › Download clients › one client: its health and facts, the actions the client
  supports (test, pause and resume all, speed limits, alternative speed), its settings (locked
  with "how to change" when the config file sets it) and delete for a client added here.
  Presentational: data and actions come in as props, so the routed screen and its story share it.
-->
<script lang="ts">
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import NumberInput from '../../../lib/components/atoms/NumberInput/NumberInput.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Switch from '../../../lib/components/atoms/Switch/Switch.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import CheckResults from '../../../lib/components/molecules/CheckResults/CheckResults.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import PropertyList, { type Property } from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import SchemaForm from '../../../lib/components/organisms/SchemaForm/SchemaForm.svelte';
  import SettingsPage from '../../../lib/components/templates/SettingsPage/SettingsPage.svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import { formatSpeed } from '../../../lib/format/quantity';
  import type { MediaKind } from '../../../lib/tokens';
  import type { DownloaderView, IntegrationRow, IntegrationTest, PluginManifest } from '../../api/types';
  import IntegrationEditor from './IntegrationEditor.svelte';
  import LifecycleBlock from './LifecycleBlock.svelte';
  import { testChecks } from './indexers';
  import type { SectionActions } from './integration-actions';
  import { categoryLines, editView, freeText, inUseText, rowStatus, versionText } from './integrations';
  import { changeHow, settingsSections } from './sections';

  /** A client action: its name and, for speed limits and alternative speed, the body. */
  export type ClientAction = 'test' | 'pause-all' | 'resume-all' | 'speed-limits' | 'alt-speed';

  interface Props {
    row?: IntegrationRow;
    client?: DownloaderView;
    manifests: PluginManifest[];
    /** Media kinds that are not disabled, for the categories. */
    kinds: MediaKind[];
    calls: SectionActions;
    /** Runs a client action; resolves with the reason when the client refuses it. */
    onclient: (action: ClientAction, body?: Record<string, unknown>) => Promise<string | void>;
    /** After a delete went through. */
    ondeleted: () => void;
    loading?: boolean;
    error?: { message: string; label: string };
    onretry?: () => void;
    initialTest?: IntegrationTest;
    initialEdit?: boolean;
  }
  let { row, client, manifests, kinds, calls, onclient, ondeleted, loading, error, onretry, initialTest, initialEdit = false }: Props = $props();

  // svelte-ignore state_referenced_locally
  let tested = $state<IntegrationTest | 'running' | undefined>(initialTest);
  // svelte-ignore state_referenced_locally
  let editing = $state(initialEdit);
  let deleting = $state(false);
  let refusal = $state<string>();
  let notice = $state<string>();
  let busy = $state(false);
  let down = $state<number | null>(0);
  let up = $state<number | null>(0);
  let shownLimits = '';

  const manifest = $derived(row ? manifests.find((m) => m.id === row.plugin) : undefined);
  const form = $derived(row && manifest ? editView(row, manifest) : undefined);
  const locked = $derived(row?.source === 'config');
  const can = (cap: string) => !!client?.capabilities?.includes(cap);
  const stats = $derived(client?.stats);

  // The limit fields follow the client's limits each time the client reports new ones.
  $effect(() => {
    const l = client?.stats?.limits;
    const id = l ? `${client!.key}:${l.downKiB}:${l.upKiB}` : '';
    if (!l || id === shownLimits) return;
    shownLimits = id;
    down = l.downKiB;
    up = l.upKiB;
  });

  // The config file can take the client over while the page is open: lock it in place.
  $effect(() => {
    if (locked && editing) {
      editing = false;
      notice = 'The config file now sets this client, so its settings are locked here.';
    }
  });

  const facts = $derived<Property[]>(row ? [
    { key: 'status', label: 'Status', value: rowStatus(row) ?? 'Not checked yet', custom: true },
    { key: 'version', label: 'Version', value: versionText(client) },
    { key: 'free', label: 'Free space', value: freeText(client) },
    { key: 'speed', label: 'Speed', value: stats ? `${formatSpeed(stats.downSpeed)} down · ${formatSpeed(stats.upSpeed)} up` : '—' },
    { key: 'categories', label: 'Categories', value: categoryLines(row, kinds).join(' · ') || 'None set' },
    { key: 'source', label: 'Source', value: locked ? 'Config' : 'Web UI', managed: locked ? (row.managedBy ?? true) : undefined },
  ] : []);

  async function run(action: ClientAction, body?: Record<string, unknown>) {
    refusal = (await onclient(action, body)) || undefined;
  }

  async function test() {
    if (!row) return;
    tested = 'running';
    tested = await calls.ontest('downloadClients', row.key);
  }

  async function confirmDelete() {
    if (!row) return;
    busy = true;
    try {
      const res = await calls.ondelete('downloadClients', row.key);
      deleting = false;
      if (!res) return ondeleted();
      refusal = res.downloads ? inUseText(res.downloads) : res.message;
    } finally {
      busy = false;
    }
  }
</script>

{#snippet value(p: Property)}
  {#if p.key === 'status' && row}
    <StatusBadge family="health" value={rowStatus(row) ?? 'unknown'} size="sm" appearance="plain" detail={row.problem ?? row.health?.lastErrorMessage} />
  {/if}
{/snippet}

<SettingsPage sections={settingsSections()} current="download-clients" title={row?.name ?? 'Download client'}
  description={row ? `${row.pluginName} · ${locked ? 'from the config file' : 'added here'}` : undefined}>
  {#snippet actions()}
    {#if row}
      <Button icon="bolt" onclick={() => void test()}>Test</Button>
      {#if can('pause-all')}
        {#if stats?.paused}<Button icon="play" onclick={() => void run('resume-all')}>Resume all</Button>
        {:else}<Button icon="pause" onclick={() => void run('pause-all')}>Pause all</Button>{/if}
      {/if}
      {#if !locked}<Button icon="pencil" onclick={() => (editing = true)}>Edit</Button>
        <Button icon="trash" variant="danger" onclick={() => { refusal = undefined; deleting = true; }}>Delete…</Button>{/if}
    {/if}
  {/snippet}

  {#if loading}
    <Skeleton lines={6} />
  {:else if error}
    <ErrorState title="This client did not load" code={error.label} {onretry} level={2}>{error.message}</ErrorState>
  {:else if !row}
    <EmptyState title="No such download client" icon="download" level={2}>It may have been deleted or renamed. <a href="#/settings/download-clients">All download clients</a></EmptyState>
  {:else}
    {#if notice}<Banner tone="info" title="Locked by the config file">{notice}</Banner>{/if}
    {#if refusal}<Banner tone="warn" title="Not done">{refusal}</Banner>{/if}
    {#if row.problem}<Banner tone="error" title="This client no longer loads">{row.problem}</Banner>{/if}
    {#if client?.statsError}<Banner tone="error" title="The client cannot be reached">{client.statsError}{#if row.health?.fixHint} {row.health.fixHint}{/if}</Banner>{/if}
    {#if tested}
      <CheckResults title="Test" keepOrder checks={tested === 'running' ? [{ id: 'connect', name: 'Connection and sign-in', status: 'running' }] : testChecks(tested)}
        onrerun={() => void test()} />
    {/if}

    <section class="block" aria-labelledby="dc-facts">
      <h2 id="dc-facts">Overview</h2>
      <PropertyList items={facts} {value} label="Client facts" />
    </section>

    {#if can('speed-limits') && stats}
      <section class="block" aria-labelledby="dc-speed">
        <h2 id="dc-speed">Speed</h2>
        <div class="limits">
          <label class="limit">Download limit <NumberInput bind:value={down} min={0} unit="KiB/s" aria-label="Download limit" /></label>
          <label class="limit">Upload limit <NumberInput bind:value={up} min={0} unit="KiB/s" aria-label="Upload limit" /></label>
          <Button onclick={() => void run('speed-limits', { downKiB: down ?? 0, upKiB: up ?? 0 })}>Set limits</Button>
        </div>
        <p class="help">0 means no limit.</p>
        <Switch checked={stats.altSpeed} label="Alternative speed" onchange={(on) => void run('alt-speed', { on })} />
      </section>
    {/if}

    {#if client}<LifecycleBlock name={row.name ?? row.key} loaded lifecycle={client.lifecycle} />{/if}

    <section class="block" aria-labelledby="dc-settings">
      <h2 id="dc-settings">Settings</h2>
      {#if locked}
        <Banner preset="managed" title="Managed by config">{changeHow(row.managedBy?.kind, row.managedBy?.file)} The key is <code>downloadClients.{row.key}</code>.</Banner>
      {/if}
      {#if form && manifest}
        {#key `${row.key}/${row.source}`}
          <SchemaForm schema={form.schema} values={form.values} meta={form.meta} label="{row.name} settings" readonly managedBanner={false} />
        {/key}
      {/if}
    </section>
  {/if}
</SettingsPage>

{#if editing && row}
  <IntegrationEditor open section="downloadClients" noun="download client" {manifests} rows={[row]} {row}
    onsave={(input) => calls.onsave('downloadClients', input, row!.key)} onclose={() => (editing = false)} />
{/if}

<ConfirmDialog open={deleting} title="Delete {row?.name ?? ''}?" confirmLabel="Delete download client" loading={busy} undoable={false}
  consequences={['lootarr stops sending grabs to this client.', 'Downloads it finished stay where they are.']}
  onconfirm={() => void confirmDelete()} oncancel={() => (deleting = false)} />

<style>
  .block { display: grid; gap: var(--space-3); min-width: 0; }
  h2 { font-size: var(--text-lg); margin-top: var(--space-2); }
  .help { color: var(--ink-muted); font-size: var(--text-md); }
  .limits { display: flex; flex-wrap: wrap; gap: var(--space-3); align-items: end; }
  .limit { display: grid; gap: var(--space-1); color: var(--ink-muted); font-size: var(--text-sm); }
  code { font-family: var(--font-mono); font-size: var(--text-sm); overflow-wrap: anywhere; }
</style>
