<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Settings › Download clients: every client from the config file and the web UI with its health,
  version and free space. Add, test, switch off and delete here; a row opens the client's page.
  Presentational: data and actions come in as props, so the routed screen and its story share it.
-->
<script lang="ts">
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Link from '../../../lib/components/atoms/Link/Link.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import CodeViewer from '../../../lib/components/molecules/CodeViewer/CodeViewer.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import type { Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import SettingsPage from '../../../lib/components/templates/SettingsPage/SettingsPage.svelte';
  import type { DownloaderView, IntegrationRow, IntegrationTest, PluginManifest } from '../../api/types';
  import type { SectionActions } from './integration-actions';
  import { freeText, rowHref, versionText } from './integrations';
  import { settingsSections, talliesOf } from './sections';
  import SectionList from './SectionList.svelte';

  interface Props {
    rows: IntegrationRow[];
    /** Live state of the running clients. */
    clients: DownloaderView[];
    manifests: PluginManifest[];
    calls: SectionActions;
    loading?: boolean;
    error?: { message: string; label: string };
    onretry?: () => void;
    onopen?: (row: IntegrationRow) => void;
    now?: Date;
    initialAdd?: string;
    initialTest?: { key: string; result: IntegrationTest };
  }
  let { rows, clients, manifests, calls, loading, error, onretry, onopen, now, initialAdd, initialTest }: Props = $props();

  let adding = $state(false);
  const clientOf = (r: IntegrationRow) => clients.find((c) => c.key === r.key);
  const extra: Column<IntegrationRow>[] = [
    { id: 'lastOk', label: 'Last OK', width: '8rem', value: (r) => r.health?.lastOkAt ?? '', phone: 'hidden', priority: -2 },
    { id: 'version', label: 'Version', width: '6rem', value: (r) => versionText(clientOf(r)), phone: 'hidden', priority: -1 },
    { id: 'free', label: 'Free space', width: '7rem', align: 'end', value: (r) => freeText(clientOf(r)), phone: 'hidden' },
  ];
  const snippet = `downloadClients:\n  box:\n    type: qbittorrent\n    url: http://box:8080\n    username: lootarr\n    password: \${env:QBIT_PASSWORD}\n`;
  const open = (r: IntegrationRow) => (onopen ? onopen(r) : (location.hash = rowHref(r)));
</script>

{#snippet extraCell(r: IntegrationRow, c: Column<IntegrationRow>)}
  {#if c.id === 'lastOk'}{#if r.health?.lastOkAt}<Timestamp value={r.health.lastOkAt} {now} />{:else}<span class="muted">—</span>{/if}
  {:else}{c.value?.(r)}{/if}
{/snippet}

<SettingsPage sections={settingsSections(undefined, talliesOf(rows))} current="download-clients" title="Download clients"
  description="Where lootarr sends grabs. Clients from the config file are locked; add more here.">
  {#snippet actions()}<Button variant="primary" icon="plus" onclick={() => (adding = true)}>Add download client</Button>{/snippet}
  <SectionList section="downloadClients" noun="download client" label="Download clients" {rows} {manifests} {calls} {extra} {extraCell}
    {loading} {error} {onretry} onopen={open} bind:adding {initialAdd} {initialTest}
    consequences={['lootarr stops sending grabs to this client.', 'Downloads it finished stay where they are.']}>
    {#snippet empty()}
      <EmptyState title="No download clients yet" icon="download" level={2}>
        Add one here, or describe it in the config file:
        <CodeViewer code={snippet} language="yaml" filename="lootarr.yaml" lineNumbers={false} download={false} />
        <Link href="#/settings/configuration">Start from the export in Configuration</Link>
        {#snippet actions()}<Button variant="primary" icon="plus" onclick={() => (adding = true)}>Add download client</Button>{/snippet}
      </EmptyState>
    {/snippet}
  </SectionList>
</SettingsPage>

<style>
  .muted { color: var(--ink-muted); }
</style>
