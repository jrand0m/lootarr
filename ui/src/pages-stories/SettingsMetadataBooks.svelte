<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): the shipped Settings › Book metadata view with invented profiles. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import MetadataBooksView from '../app/screens/settings/MetadataBooksView.svelte';
  import { kinds } from '../lib/storybook/fixtures';
  import { metadataProfiles } from '../lib/storybook/book-fixtures';

  interface Props { view?: 'list' | 'errors' | 'noProvider' | 'disabled' }
  let { view = 'list' }: Props = $props();
  const provider = { name: 'Open Library', status: 'ok' as const, href: '#/settings/plugins/openlibrary' };
</script>

<Shell path="/settings" kinds={[...kinds, 'book']}>
  <MetadataBooksView rows={metadataProfiles} provider={view === 'noProvider' ? undefined : provider} disabled={view === 'disabled'}
    editing={view === 'errors' ? 'english' : undefined} editErrors={view === 'errors' ? { minPages: 'Use 0 or more pages.', name: 'Another profile has this name.' } : {}}
    onsave={async () => undefined} />
</Shell>
