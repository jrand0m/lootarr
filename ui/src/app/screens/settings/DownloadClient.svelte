<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Settings › Download clients › one client (routed): loads the row and the client's live state, runs client actions with a toast, refreshes on health, integration and config events. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { ApiError, toApiError } from '../../api/client';
  import type { DownloaderView, IntegrationRow, PluginManifest } from '../../api/types';
  import type { ScreenProps } from '../../screen';
  import DownloadClientView, { type ClientAction } from './DownloadClientView.svelte';
  import { sectionActions } from './integration-actions';

  let { params = {} }: ScreenProps = $props();
  const { api, live, toasts, status, navigate } = app();

  const key = $derived(params.key ?? '');
  const row = new Resource(async (s) => {
    try {
      return await api.get<IntegrationRow>(`integrations/downloadClients/${encodeURIComponent(key)}`, undefined, s);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) return null;
      throw e;
    }
  });
  const client = new Resource(async (s) => {
    try {
      return await api.get<DownloaderView>(`downloaders/${encodeURIComponent(key)}`, undefined, s);
    } catch {
      return null; // not running (disabled or broken): the page shows "—"
    }
  });
  const plugins = new Resource((s) => api.list<PluginManifest>('plugins', undefined, s));
  const reload = () => { void row.load(true); void client.load(true); };
  const calls = sectionActions(api, reload);

  onMount(() => {
    void row.load();
    void client.load();
    void plugins.load();
    if (!status.data) void status.load();
    const off = refetchOn(live, ['health.changed', 'integration.changed', 'config.applied'], reload);
    return off;
  });

  const done: Record<ClientAction, string> = {
    test: 'The client answered', 'pause-all': 'Paused every download', 'resume-all': 'Resumed every download',
    'speed-limits': 'Speed limits set', 'alt-speed': 'Alternative speed changed',
  };

  async function onclient(action: ClientAction, body?: Record<string, unknown>) {
    try {
      client.data = await api.post<DownloaderView>(`downloaders/${encodeURIComponent(key)}/${action}`, body);
      toasts.push({ tone: 'ok', message: done[action] });
    } catch (e) {
      const err = toApiError(e);
      if (err.status === 501) return `${row.data?.pluginName ?? 'This client'} cannot do that.`;
      toasts.push({ tone: 'error', message: 'The client did not do that', detail: err.message });
    }
  }
</script>

<DownloadClientView row={row.data ?? undefined} client={client.data ?? undefined} manifests={plugins.data ?? []}
  kinds={status.data?.enabledKinds ?? []} {calls} {onclient} ondeleted={() => navigate('/settings/download-clients')}
  loading={row.loading && row.data === undefined} error={row.error ? { message: row.error.message, label: row.error.label } : undefined}
  onretry={() => void row.load()} />
