<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Settings › Download clients (routed): loads the rows, the clients' live state and the plugins, refreshes on health, integration and config events. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import type { DownloaderView, IntegrationRow, PluginManifest } from '../../api/types';
  import DownloadClientsView from './DownloadClientsView.svelte';
  import { sectionActions } from './integration-actions';

  const { api, live } = app();

  const rows = new Resource((s) => api.list<IntegrationRow>('integrations', { section: 'downloadClients' }, s));
  const clients = new Resource((s) => api.list<DownloaderView>('downloaders', undefined, s));
  const plugins = new Resource((s) => api.list<PluginManifest>('plugins', undefined, s));
  const reload = () => { void rows.load(true); void clients.load(true); };
  const calls = sectionActions(api, reload);

  onMount(() => {
    void rows.load();
    void clients.load();
    void plugins.load();
    const offs = [
      refetchOn(live, ['health.changed', 'integration.changed', 'config.applied'], reload),
      refetchOn(live, ['plugin.loaded'], () => void plugins.load(true)),
    ];
    return () => offs.forEach((off) => off());
  });

  const failed = $derived(rows.error ?? plugins.error);
</script>

<DownloadClientsView rows={rows.data ?? []} clients={clients.data ?? []} manifests={plugins.data ?? []} {calls}
  loading={rows.loading && !rows.data} error={failed ? { message: failed.message, label: failed.label } : undefined}
  onretry={() => { void rows.load(); void plugins.load(); }} />
