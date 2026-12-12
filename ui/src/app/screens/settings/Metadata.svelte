<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Settings › Metadata (routed): loads the providers and plugins; /settings/metadata/:key opens one in the drawer. Refreshes on health, integration, config and media kind events. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import type { IntegrationRow, PluginManifest } from '../../api/types';
  import type { ScreenProps } from '../../screen';
  import MetadataView from './MetadataView.svelte';
  import { sectionActions } from './integration-actions';

  let { params = {} }: ScreenProps = $props();
  const { api, live, navigate } = app();

  const rows = new Resource((s) => api.list<IntegrationRow>('integrations', { section: 'metadata' }, s));
  const plugins = new Resource((s) => api.list<PluginManifest>('plugins', undefined, s));
  const calls = sectionActions(api, () => void rows.load(true));

  onMount(() => {
    void rows.load();
    void plugins.load();
    const offs = [
      refetchOn(live, ['health.changed', 'integration.changed', 'config.applied', 'mediakind.mode_changed'], () => void rows.load(true)),
      refetchOn(live, ['plugin.loaded'], () => void plugins.load(true)),
    ];
    return () => offs.forEach((off) => off());
  });

  const failed = $derived(rows.error ?? plugins.error);
</script>

<MetadataView rows={rows.data ?? []} manifests={plugins.data ?? []} {calls} current={params.key}
  onopen={(r) => navigate(`/settings/metadata/${encodeURIComponent(r.key)}`)} onclose={() => navigate('/settings/metadata')}
  loading={rows.loading && !rows.data} error={failed ? { message: failed.message, label: failed.label } : undefined}
  onretry={() => { void rows.load(); void plugins.load(); }} />
