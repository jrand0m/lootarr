<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Settings › Connections › one connection (routed): loads the row by "section.key", refreshes on health, integration and config events. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { ApiError } from '../../api/client';
  import type { IntegrationRow, PluginManifest } from '../../api/types';
  import type { ScreenProps } from '../../screen';
  import ConnectionView from './ConnectionView.svelte';
  import { sectionActions } from './integration-actions';
  import { connectionRef } from './integrations';

  let { params = {} }: ScreenProps = $props();
  const { api, live, navigate } = app();

  const ref = $derived(connectionRef(params.id ?? ''));
  const row = new Resource(async (s) => {
    if (!ref) return null;
    try {
      return await api.get<IntegrationRow>(`integrations/${ref.section}/${encodeURIComponent(ref.key)}`, undefined, s);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) return null;
      throw e;
    }
  });
  const plugins = new Resource((s) => api.list<PluginManifest>('plugins', undefined, s));
  const calls = sectionActions(api, () => void row.load(true));

  onMount(() => {
    void row.load();
    void plugins.load();
    return refetchOn(live, ['health.changed', 'integration.changed', 'config.applied'], () => void row.load(true));
  });
</script>

<ConnectionView row={row.data ?? undefined} manifests={plugins.data ?? []} {calls} ondeleted={() => navigate('/settings/connections')}
  loading={row.loading && row.data === undefined} error={row.error ? { message: row.error.message, label: row.error.label } : undefined}
  onretry={() => void row.load()} />
