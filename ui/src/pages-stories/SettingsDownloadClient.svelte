<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Settings › Download clients › one client over the shipped view: locked or editable, tested, paused, limited, unreachable. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import DownloadClientView from '../app/screens/settings/DownloadClientView.svelte';
  import type { DownloaderView } from '../app/api/types';
  import { downloaderViews, integrationFailed, integrationManifests, integrationPassed, rowsOf, storyActions } from '../lib/storybook/integration-fixtures';

  interface Props {
    view?: 'locked' | 'env' | 'editable' | 'passed' | 'failed' | 'edit' | 'paused' | 'limits' | 'alt' | 'unreachable' | 'loading' | 'error';
  }
  let { view = 'locked' }: Props = $props();

  const [harbour, dockside] = rowsOf('downloadClients');
  const ui = $derived(['editable', 'failed', 'edit', 'unreachable'].includes(view));
  const row = $derived(view === 'loading' || view === 'error' ? undefined
    : view === 'env' ? { ...harbour, managedBy: { key: 'downloadClients.harbourbox', kind: 'env' } }
    : ui ? dockside : harbour);
  const base = downloaderViews[0];
  const client = $derived<DownloaderView | undefined>(view === 'unreachable' ? downloaderViews[1]
    : view === 'editable' || view === 'failed' || view === 'edit' ? { ...base, key: 'dockside', name: dockside.name, type: 'sabnzbd', health: dockside.health }
    : view === 'paused' ? { ...base, stats: { ...base.stats!, paused: true, downSpeed: 0, upSpeed: 0 } }
    : view === 'limits' ? { ...base, stats: { ...base.stats!, limits: { downKiB: 20480, upKiB: 1024 } } }
    : view === 'alt' ? { ...base, stats: { ...base.stats!, altSpeed: true } }
    : base);
</script>

<Shell path="/settings">
  <DownloadClientView {row} {client} manifests={integrationManifests} kinds={['tv', 'movie', 'music']} calls={storyActions()}
    onclient={async (a) => (a === 'speed-limits' && view === 'unreachable' ? 'SABnzbd cannot do that.' : undefined)} ondeleted={() => {}}
    loading={view === 'loading'} error={view === 'error' ? { message: 'The server did not answer.', label: 'Could not load the client' } : undefined}
    onretry={() => {}} initialTest={view === 'passed' ? integrationPassed : view === 'failed' ? integrationFailed : undefined} initialEdit={view === 'edit'} />
</Shell>
