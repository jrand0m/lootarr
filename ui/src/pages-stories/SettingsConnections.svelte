<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Settings › Connections over the shipped view: notifications, media servers and chat bots. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import ConnectionsView from '../app/screens/settings/ConnectionsView.svelte';
  import { integrationFailed, integrationManifests, rowsOf, storyActions } from '../lib/storybook/integration-fixtures';

  interface Props {
    view?: 'notifications' | 'mediaServers' | 'chatbots' | 'empty' | 'add' | 'tested' | 'loading' | 'error';
  }
  let { view = 'notifications' }: Props = $props();

  const rows = $derived(view === 'loading' || view === 'error' ? [] : view === 'empty' ? rowsOf('chatbots') : rowsOf('notifications', 'mediaServers', 'chatbots'));
  const tab = $derived(view === 'mediaServers' || view === 'chatbots' ? view : view === 'empty' ? 'mediaServers' : 'notifications');
</script>

<Shell path="/settings">
  <ConnectionsView {rows} manifests={integrationManifests} calls={storyActions(['phone'])} {tab}
    loading={view === 'loading'} error={view === 'error' ? { message: 'The server did not answer.', label: 'Could not load connections' } : undefined}
    onretry={() => {}} onopen={() => {}} initialAdd={view === 'add' ? 'native' : undefined}
    initialTest={view === 'tested' ? { key: 'phone', result: integrationFailed } : undefined} />
</Shell>
