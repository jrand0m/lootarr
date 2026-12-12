<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Settings › Connections (routed): loads notifications, media servers and chat bots and the plugins, refreshes on health, integration and config events. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import type { IntegrationRow, PluginManifest } from '../../api/types';
  import ConnectionsView from './ConnectionsView.svelte';
  import { sectionActions } from './integration-actions';

  const { api, live } = app();
  const shown = new Set(['notifications', 'mediaServers', 'chatbots']);

  const rows = new Resource(async (s) => (await api.list<IntegrationRow>('integrations', undefined, s)).filter((r) => shown.has(r.section)));
  const plugins = new Resource((s) => api.list<PluginManifest>('plugins', undefined, s));
  const calls = sectionActions(api, () => void rows.load(true));

  onMount(() => {
    void rows.load();
    void plugins.load();
    const offs = [
      refetchOn(live, ['health.changed', 'integration.changed', 'config.applied'], () => void rows.load(true)),
      refetchOn(live, ['plugin.loaded'], () => void plugins.load(true)),
    ];
    return () => offs.forEach((off) => off());
  });

  const failed = $derived(rows.error ?? plugins.error);
</script>

<ConnectionsView rows={rows.data ?? []} manifests={plugins.data ?? []} {calls}
  loading={rows.loading && !rows.data} error={failed ? { message: failed.message, label: failed.label } : undefined}
  onretry={() => { void rows.load(); void plugins.load(); }} />
