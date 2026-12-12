<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Settings › Connections: notifications, media servers and chat bots, one tab each, from the
  config file and the web UI with their health. Notifications show what they receive. Chat bots
  are set in the config file only. A row opens the connection's page.
  Presentational: data and actions come in as props, so the routed screen and its story share it.
-->
<script lang="ts">
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import Tabs from '../../../lib/components/molecules/Tabs/Tabs.svelte';
  import type { Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import SettingsPage from '../../../lib/components/templates/SettingsPage/SettingsPage.svelte';
  import type { IntegrationRow, IntegrationSection, IntegrationTest, PluginManifest } from '../../api/types';
  import type { SectionActions } from './integration-actions';
  import { receivesText, rowHref } from './integrations';
  import { settingsSections, talliesOf } from './sections';
  import SectionList from './SectionList.svelte';

  type Tab = 'notifications' | 'mediaServers' | 'chatbots';

  interface Props {
    rows: IntegrationRow[];
    manifests: PluginManifest[];
    calls: SectionActions;
    loading?: boolean;
    error?: { message: string; label: string };
    onretry?: () => void;
    onopen?: (row: IntegrationRow) => void;
    tab?: Tab;
    initialAdd?: string;
    initialTest?: { key: string; result: IntegrationTest };
  }
  let { rows, manifests, calls, loading, error, onretry, onopen, tab = 'notifications', initialAdd, initialTest }: Props = $props();

  // svelte-ignore state_referenced_locally
  let current = $state<string>(tab);
  let adding = $state(false);

  const groups: Record<Tab, { label: string; noun: string; empty: string; consequences: string[] }> = {
    notifications: { label: 'Notifications', noun: 'notification', empty: 'Send grabs, imports and problems to your phone or chat.',
      consequences: ['lootarr stops sending messages to these services.'] },
    mediaServers: { label: 'Media servers', noun: 'media server', empty: 'Tell your media server to rescan after each import.',
      consequences: ['lootarr stops telling this server about imports.'] },
    chatbots: { label: 'Chat', noun: 'chat bot', empty: 'Chat bots are set in the config file.', consequences: [] },
  };
  const tabs = $derived((Object.keys(groups) as Tab[]).map((id) => ({ id, label: groups[id].label, count: rows.filter((r) => r.section === id).length })));
  const receives: Column<IntegrationRow>[] = [{ id: 'receives', label: 'Receives', value: (r) => receivesText(r), phone: 'hidden', priority: -1 }];
  const open = (r: IntegrationRow) => (onopen ? onopen(r) : (location.hash = rowHref(r)));
</script>

<SettingsPage sections={settingsSections(undefined, talliesOf(rows))} current="connections" title="Connections"
  description="Notifications, media servers and chat bots lootarr talks to.">
  {#snippet actions()}
    {#if current !== 'chatbots'}<Button variant="primary" icon="plus" onclick={() => (adding = true)}>Add {groups[current as Tab].noun}</Button>{/if}
  {/snippet}
  <Tabs {tabs} bind:value={current} label="Connection kinds">
    {#snippet children(id)}
      {@const g = groups[id as Tab]}
      <div class="tab">
        {#key id}
          <SectionList section={id as IntegrationSection} noun={g.noun} label={g.label} rows={rows.filter((r) => r.section === id)} {manifests} {calls}
            extra={id === 'notifications' ? receives : []} {loading} {error} {onretry} onopen={open} consequences={g.consequences}
            bind:adding initialAdd={id === tab ? initialAdd : undefined} initialTest={id === tab ? initialTest : undefined}>
            {#snippet empty()}
              <EmptyState title="No {g.label.toLowerCase()} yet" icon="plug" level={2}>{g.empty}</EmptyState>
            {/snippet}
          </SectionList>
        {/key}
      </div>
    {/snippet}
  </Tabs>
</SettingsPage>

<style>
  .tab { padding-block-start: var(--space-3); min-width: 0; }
</style>
