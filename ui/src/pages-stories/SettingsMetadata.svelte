<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Settings › Metadata over the shipped view: providers from the config file and the web UI, with the detail drawer. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import MetadataView from '../app/screens/settings/MetadataView.svelte';
  import { FIXTURE_NOW, integrationManifests, rowsOf, storyActions } from '../lib/storybook/integration-fixtures';

  interface Props {
    view?: 'list' | 'managed' | 'failing' | 'add' | 'empty' | 'loading' | 'error';
  }
  let { view = 'list' }: Props = $props();

  const rows = $derived(view === 'empty' || view === 'loading' || view === 'error' ? [] : rowsOf('metadata'));
  const current = $derived(view === 'managed' ? 'tmdb' : view === 'failing' ? 'mb' : undefined);
</script>

<Shell path="/settings">
  <MetadataView {rows} manifests={integrationManifests} calls={storyActions()} {current} onopen={() => {}} onclose={() => {}} now={FIXTURE_NOW}
    loading={view === 'loading'} error={view === 'error' ? { message: 'The server did not answer.', label: 'Could not load metadata providers' } : undefined}
    onretry={() => {}} initialAdd={view === 'add' ? 'musicbrainz' : undefined} />
</Shell>
