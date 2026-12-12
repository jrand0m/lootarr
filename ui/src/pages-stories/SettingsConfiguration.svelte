<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Settings › Configuration over the shipped view: where config comes from, its last apply and the export. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import ConfigurationView from '../app/screens/settings/ConfigurationView.svelte';
  import type { ConfigStatus } from '../app/api/types';
  import type { ExportFormat } from '../app/screens/settings/configuration';
  import {
    configStatusArgs, configStatusDefaults, configStatusEnv, configStatusFailed, configStatusFile, configStatusIgnored, exportEnv, exportYaml, FIXTURE_NOW,
  } from '../lib/storybook/integration-fixtures';

  type View = 'file' | 'failed' | 'ignored' | 'env' | 'args' | 'defaults' | 'loading' | 'error' | 'offline';
  interface Props {
    view?: View;
    format?: ExportFormat;
    full?: boolean;
  }
  let { view = 'file', format: start = 'yaml', full: startFull = false }: Props = $props();

  // svelte-ignore state_referenced_locally
  let format = $state<ExportFormat>(start);
  // svelte-ignore state_referenced_locally
  let full = $state(startFull);
  const statuses: Partial<Record<View, ConfigStatus>> = {
    file: configStatusFile, offline: configStatusFile, failed: configStatusFailed, ignored: configStatusIgnored,
    env: configStatusEnv, args: configStatusArgs, defaults: configStatusDefaults,
  };
  const exported = $derived(format === 'yaml' ? exportYaml + (full ? 'server:\n  port: 8989\n' : '') : exportEnv + (full ? 'LOOTARR_SERVER_PORT=8989\n' : ''));
</script>

<Shell path="/settings" connection={view === 'offline' ? 'offline' : 'live'} offlineSince="2026-12-08T14:55:00Z">
  <ConfigurationView status={statuses[view]} exported={view === 'loading' || view === 'error' ? undefined : exported} {format} {full}
    onformat={(f) => (format = f)} onfull={(on) => (full = on)} now={FIXTURE_NOW} loading={view === 'loading'} onretry={() => {}}
    error={view === 'error' ? { message: 'The server did not answer.', label: 'Could not load the configuration' } : undefined} />
</Shell>
