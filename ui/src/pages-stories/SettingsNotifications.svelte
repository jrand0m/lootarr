<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Page composition (story only): Settings › Connections › one connection over the shipped view.
  A notification builds service URLs from typed forms (ntfy, Pushover, Webhook) or takes a raw URL,
  picks the events it receives and its template, and sends a test. Media servers and chat bots
  share the page.
-->
<script lang="ts">
  import Shell from './Shell.svelte';
  import ConnectionView from '../app/screens/settings/ConnectionView.svelte';
  import { integrationFailed, integrationManifests, integrationPassed, rowsOf, storyActions } from '../lib/storybook/integration-fixtures';

  interface Props {
    tab?: 'ntfy' | 'pushover' | 'webhook' | 'raw';
    view?: 'notifier' | 'passed' | 'failed' | 'confirm' | 'locked' | 'mediaServer' | 'chatbot' | 'loading' | 'error';
  }
  let { tab = 'ntfy', view = 'notifier' }: Props = $props();

  const [phone, family] = rowsOf('notifications');
  const [plex] = rowsOf('mediaServers');
  const [bot] = rowsOf('chatbots');
  const row = $derived(view === 'loading' || view === 'error' ? undefined : view === 'locked' ? family : view === 'mediaServer' ? plex : view === 'chatbot' ? bot : phone);
  const urls = ['ntfy://ntfy.example/lootarr-alerts'];
</script>

<Shell path="/settings">
  <ConnectionView {row} manifests={integrationManifests} calls={storyActions([])} ondeleted={() => {}} service={tab}
    initialUrls={view === 'confirm' ? urls : []}
    initialTest={view === 'passed' ? integrationPassed : view === 'failed' ? integrationFailed : undefined}
    initialStep={view === 'confirm' ? { step: 'confirm', input: { key: 'phone', plugin: 'native', settings: { urls } }, test: integrationFailed } : undefined}
    loading={view === 'loading'} error={view === 'error' ? { message: 'The server did not answer.', label: 'Could not load the connection' } : undefined}
    onretry={() => {}} />
</Shell>
