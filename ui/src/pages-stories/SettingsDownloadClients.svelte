<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Settings › Download clients over the shipped view, with fixture rows, live client state and in-memory actions. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import DownloadClientsView from '../app/screens/settings/DownloadClientsView.svelte';
  import { downloaderViews, FIXTURE_NOW, integrationFailed, integrationManifests, rowsOf, storyActions } from '../lib/storybook/integration-fixtures';

  interface Props {
    view?: 'mixed' | 'managed' | 'failing' | 'empty' | 'loading' | 'error' | 'add' | 'tested' | 'offline';
  }
  let { view = 'mixed' }: Props = $props();

  const all = rowsOf('downloadClients');
  const rows = $derived(view === 'empty' || view === 'loading' || view === 'error' ? [] : view === 'managed' ? all.slice(0, 1) : view === 'failing' ? all.slice(1) : all);
</script>

<Shell path="/settings" connection={view === 'offline' ? 'offline' : 'live'} offlineSince="2026-12-08T14:55:00Z">
  <DownloadClientsView {rows} clients={downloaderViews} manifests={integrationManifests} calls={storyActions()} now={FIXTURE_NOW}
    loading={view === 'loading'} error={view === 'error' ? { message: 'The server did not answer.', label: 'Could not load download clients' } : undefined}
    onretry={() => {}} onopen={() => {}} initialAdd={view === 'add' ? 'qbittorrent' : undefined}
    initialTest={view === 'tested' ? { key: 'dockside', result: integrationFailed } : undefined} />
</Shell>
