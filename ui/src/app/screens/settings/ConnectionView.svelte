<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Settings › Connections › one connection. A notification: service URLs built from typed forms
  (ntfy, Pushover, Webhook) or given raw, the events it receives, its message template and
  "Send test". A media server: its settings and Test. A chat bot: its facts, read-only. Every
  change is tested before it is saved, with "Save anyway" when the test fails; the config file
  locks what it sets. Presentational: data and actions come in as props.
-->
<script lang="ts">
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import CheckResults from '../../../lib/components/molecules/CheckResults/CheckResults.svelte';
  import CodeViewer from '../../../lib/components/molecules/CodeViewer/CodeViewer.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import PropertyList, { type Property } from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import Tabs from '../../../lib/components/molecules/Tabs/Tabs.svelte';
  import TextField from '../../../lib/components/molecules/TextField/TextField.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import SchemaForm from '../../../lib/components/organisms/SchemaForm/SchemaForm.svelte';
  import ToggleMatrix, { type MatrixValue } from '../../../lib/components/organisms/ToggleMatrix/ToggleMatrix.svelte';
  import SettingsPage from '../../../lib/components/templates/SettingsPage/SettingsPage.svelte';
  import type { FormValues } from '../../../lib/forms/schema';
  import type { IntegrationInput, IntegrationRow, IntegrationTest, PluginManifest } from '../../api/types';
  import IntegrationEditor from './IntegrationEditor.svelte';
  import { testChecks } from './indexers';
  import type { SectionActions } from './integration-actions';
  import { afterSave, anyway, editView, groupMatrix, groupsOf, notificationGroups, rowStatus, type SaveStep } from './integrations';
  import { buildUrl, maskUrl, serviceSchemas, services, type Service } from './notifier-urls';
  import { changeHow, settingsSections } from './sections';

  interface Props {
    row?: IntegrationRow;
    manifests: PluginManifest[];
    calls: SectionActions;
    ondeleted: () => void;
    loading?: boolean;
    error?: { message: string; label: string };
    onretry?: () => void;
    /** Story states. */
    service?: string;
    initialUrls?: string[];
    initialTest?: IntegrationTest;
    initialStep?: SaveStep;
  }
  let { row, manifests, calls, ondeleted, loading, error, onretry, service = 'ntfy', initialUrls = [], initialTest, initialStep }: Props = $props();

  // svelte-ignore state_referenced_locally
  let tab = $state(service);
  // svelte-ignore state_referenced_locally
  let urls = $state<string[]>([...initialUrls]);
  let raw = $state('');
  // svelte-ignore state_referenced_locally
  let tested = $state<IntegrationTest | 'running' | undefined>(initialTest);
  // svelte-ignore state_referenced_locally
  let step = $state<SaveStep>(initialStep ?? { step: 'form' });
  let editing = $state(false);
  let deleting = $state(false);
  let refusal = $state<string>();
  let busy = $state(false);
  // svelte-ignore state_referenced_locally
  let title = $state(String((row?.settings.template as Record<string, unknown> | undefined)?.title ?? ''));
  // svelte-ignore state_referenced_locally
  let body = $state(String((row?.settings.template as Record<string, unknown> | undefined)?.body ?? ''));

  const locked = $derived(row?.source === 'config');
  const readOnly = $derived(locked || !row?.editable);
  const notifier = $derived(row?.section === 'notifications');
  const manifest = $derived(row ? manifests.find((m) => m.id === row.plugin) : undefined);
  const form = $derived(row && manifest ? editView(row, manifest) : undefined);
  const kindNoun = $derived(notifier ? 'notification' : row?.section === 'mediaServers' ? 'media server' : 'chat bot');
  const matrix = $derived(row ? groupMatrix(row) : {});
  const facts = $derived<Property[]>(row ? [
    { key: 'status', label: 'Status', value: rowStatus(row) ?? 'Not checked yet', custom: true },
    { key: 'type', label: 'Type', value: row.pluginName },
    { key: 'source', label: 'Source', value: locked ? 'Config' : 'Web UI', managed: locked ? (row.managedBy ?? true) : undefined },
    ...(row.secretsSet.length ? [{ key: 'secrets', label: 'Secrets stored', value: row.secretsSet.join(', ') }] : []),
  ] : []);

  /** Saves a change; a failed test asks whether to keep it anyway. */
  async function save(input: IntegrationInput) {
    if (!row) return;
    const r = await calls.onsave(row.section, input, row.key);
    step = afterSave(input, r);
    if (r?.test) tested = r.test;
    refusal = r && !r.test ? (r.message ?? Object.values(r.fields ?? {}).join(' ')) : undefined;
    if (step.step === 'done') urls = [];
  }

  async function keepAnyway() {
    if (step.step !== 'confirm') return;
    busy = true;
    try {
      await save(anyway(step.input));
    } finally {
      busy = false;
    }
  }

  function addService(v: FormValues) {
    urls = [...urls, buildUrl(tab as Service, v)];
  }

  async function test() {
    if (!row) return;
    tested = 'running';
    tested = await calls.ontest(row.section, row.key);
  }

  async function confirmDelete() {
    if (!row) return;
    busy = true;
    try {
      const res = await calls.ondelete(row.section, row.key);
      deleting = false;
      if (!res) return ondeleted();
      refusal = res.message;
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

<SettingsPage sections={settingsSections()} current="connections" title={row?.name ?? 'Connection'}
  description={row ? `${row.pluginName} · ${locked ? 'from the config file' : 'added here'}` : undefined}>
  {#snippet actions()}
    {#if row}
      <Button icon="bolt" disabled={!row.enabled} onclick={() => void test()}>{notifier ? 'Send test' : 'Test'}</Button>
      {#if !readOnly && !notifier}<Button icon="pencil" onclick={() => (editing = true)}>Edit</Button>{/if}
      {#if !readOnly}<Button icon="trash" variant="danger" onclick={() => { refusal = undefined; deleting = true; }}>Delete…</Button>{/if}
    {/if}
  {/snippet}

  {#if loading}
    <Skeleton lines={6} />
  {:else if error}
    <ErrorState title="This connection did not load" code={error.label} {onretry} level={2}>{error.message}</ErrorState>
  {:else if !row}
    <EmptyState title="No such connection" icon="plug" level={2}>It may have been deleted. <a href="#/settings/connections">All connections</a></EmptyState>
  {:else}
    {#if locked}
      <Banner preset="managed" title="Managed by config">{changeHow(row.managedBy?.kind, row.managedBy?.file)} The key is <code>{row.section}.{row.key}</code>.</Banner>
    {:else if !row.editable}
      <Banner tone="info" title="Set in the config file">Chat bots are set in the config file; this page shows how they are doing.</Banner>
    {/if}
    {#if refusal}<Banner tone="warn" title="Not saved">{refusal}</Banner>{/if}
    {#if tested}
      <CheckResults title={notifier ? 'Test message' : 'Test'} keepOrder onrerun={() => void test()}
        checks={tested === 'running' ? [{ id: 'connect', name: 'Connection and sign-in', status: 'running' }] : testChecks(tested)} />
    {/if}

    <section class="block" aria-labelledby="cn-facts">
      <h2 id="cn-facts">Overview</h2>
      <PropertyList items={facts} {value} label="Connection facts" />
    </section>

    {#if notifier}
      <section class="block" aria-labelledby="cn-services">
        <h2 id="cn-services">Services</h2>
        <p class="help">{row.secretsSet.includes('urls') ? 'Service URLs are stored as secrets and never shown. Add new ones below to replace them.' : 'Add the services this connection sends to.'}</p>
        {#if !readOnly}
          <div class="panel">
            <Tabs tabs={services} bind:value={tab} label="Services">
              {#snippet children(id)}
                <div class="tab">
                  {#if id === 'raw'}
                    <TextField label="Service URL" bind:value={raw} mono help="Any service URL the notifier knows, such as telegram://… Stored as a secret: never logged or exported in clear." />
                    <div><Button disabled={!raw.trim()} onclick={() => { urls = [...urls, raw.trim()]; raw = ''; }}>Add this URL</Button></div>
                  {:else}
                    {#key id}
                      <SchemaForm schema={serviceSchemas[id as Service]} label="{services.find((s) => s.id === id)?.label} service" saveLabel="Add this service" onsave={addService} />
                    {/key}
                  {/if}
                </div>
              {/snippet}
            </Tabs>
          </div>
          {#if urls.length}
            <CodeViewer code={urls.map(maskUrl).join('\n')} label="New service URLs, masked" filename="New service URLs" lineNumbers={false} download={false} wrap />
            <div class="row">
              <Button variant="primary" onclick={() => void save({ settings: { urls } })}>Test and save {urls.length === 1 ? 'the service' : `${urls.length} services`}</Button>
              <Button variant="ghost" onclick={() => (urls = [])}>Discard</Button>
            </div>
          {/if}
        {/if}
      </section>

      <section class="block" aria-labelledby="cn-events">
        <h2 id="cn-events">Events</h2>
        <p class="help">What this connection sends a message about.</p>
        <ToggleMatrix rows={notificationGroups} columns={[{ id: 'send', label: 'Send' }]} value={matrix} label="Events this connection sends" rowHeader="Event"
          readonly={readOnly} onchange={(v: MatrixValue) => void save({ settings: { on: groupsOf(v) } })} />
      </section>

      <section class="block" aria-labelledby="cn-template">
        <h2 id="cn-template">Message</h2>
        <p class="help">Go templates: <code>{'{{.Title}}'}</code> and <code>{'{{.Body}}'}</code> hold the built-in text. Leave both empty for the built-in message.</p>
        <TextField label="Title template" bind:value={title} mono disabled={readOnly} placeholder={'[lootarr] {{.Title}}'} />
        <TextField label="Message template" bind:value={body} mono disabled={readOnly} placeholder={'{{.Body}}'} />
        {#if !readOnly}<div><Button onclick={() => void save({ settings: { template: { title, body } } })}>Test and save the message</Button></div>{/if}
      </section>
    {:else if form && manifest}
      <section class="block" aria-labelledby="cn-settings">
        <h2 id="cn-settings">Settings</h2>
        {#key `${row.key}/${row.source}`}
          <SchemaForm schema={form.schema} values={form.values} meta={form.meta} label="{row.name} settings" readonly managedBanner={false} />
        {/key}
      </section>
    {/if}
  {/if}
</SettingsPage>

{#if editing && row}
  <IntegrationEditor open section={row.section} noun={kindNoun} {manifests} rows={[row]} {row}
    onsave={(input) => calls.onsave(row!.section, input, row!.key)} onclose={() => (editing = false)} />
{/if}

<ConfirmDialog open={step.step === 'confirm'} title="Save although the test failed?" confirmLabel="Save anyway" variant="primary" loading={busy}
  consequences={[step.step === 'confirm' ? `The test said: ${step.test.message}.` : '', 'lootarr keeps the change and shows the connection as failing until it works.']}
  undoable="You can change it again later." onconfirm={() => void keepAnyway()} oncancel={() => (step = { step: 'form' })} />

<ConfirmDialog open={deleting} title="Delete {row?.name ?? ''}?" confirmLabel="Delete {kindNoun}" loading={busy} undoable={false}
  consequences={[notifier ? 'lootarr stops sending messages to these services.' : 'lootarr stops telling this server about imports.']}
  onconfirm={() => void confirmDelete()} oncancel={() => (deleting = false)} />

<style>
  .block { display: grid; gap: var(--space-3); min-width: 0; }
  h2 { font-size: var(--text-lg); margin-top: var(--space-2); }
  .help { color: var(--ink-muted); font-size: var(--text-md); max-width: var(--measure); }
  .panel { padding: var(--space-2) var(--space-5) var(--space-5); background: var(--surface-raised); border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); min-width: 0; }
  .tab { display: grid; gap: var(--space-3); padding-block-start: var(--space-3); min-width: 0; }
  .row { display: flex; gap: var(--space-2); flex-wrap: wrap; }
  code { font-family: var(--font-mono); font-size: var(--text-sm); overflow-wrap: anywhere; }
</style>
