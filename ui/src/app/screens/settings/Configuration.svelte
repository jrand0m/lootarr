<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Settings › Configuration (routed): loads the config status and the export, refreshes on config applies and integration changes. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import type { ConfigStatus } from '../../api/types';
  import ConfigurationView from './ConfigurationView.svelte';
  import type { ExportFormat } from './configuration';

  const { api, live } = app();

  let format = $state<ExportFormat>('yaml');
  let full = $state(false);
  const status = new Resource((s) => api.get<ConfigStatus>('config/status', undefined, s));
  const exported = new Resource(() => api.text('config/export', { format, full }));
  const reload = () => { void status.load(true); void exported.load(true); };

  onMount(() => {
    void status.load();
    void exported.load();
    return refetchOn(live, ['config.applied', 'config.apply_failed', 'integration.changed'], reload);
  });

  function onformat(f: ExportFormat) {
    format = f;
    exported.data = undefined;
    void exported.load();
  }
  function onfull(on: boolean) {
    full = on;
    void exported.load(true);
  }
</script>

<ConfigurationView status={status.data} exported={exported.data} {format} {full} {onformat} {onfull}
  loading={status.loading && !status.data} error={status.error ? { message: status.error.message, label: status.error.label } : undefined}
  onretry={() => void status.load()} />
