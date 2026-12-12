<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Settings › Import & naming over the shipped view: templates per kind with live examples and the import facts. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import ImportNamingView from '../app/screens/settings/ImportNamingView.svelte';
  import type { NamingView } from '../app/api/types';
  import { namingView } from '../lib/storybook/integration-fixtures';

  interface Props {
    view?: 'three' | 'two' | 'loading' | 'error';
  }
  let { view = 'three' }: Props = $props();

  const music: NamingView['kinds'][number] = { kind: 'music', rename: false, colon: 'delete', templates: [
    { field: 'artistFolder', label: 'Artist folder', doc: 'Folder of an artist.', template: '{Artist Name}' },
    { field: 'trackFile', label: 'Track file', doc: 'File of a track.', template: '{track:00} - {Track Title}' },
  ], examples: [
    { sample: 'Long title', folder: 'The Harbour Lights Orchestra', file: '03-night_crossing.flac' },
    { sample: 'Colon in the title', folder: 'Tides', file: '01-tides_the_return.flac' },
    { sample: 'Multi-part', folder: 'The Long Haul', file: '02-part_two.flac' },
  ] };
  const data = $derived<NamingView | undefined>(view === 'loading' || view === 'error' ? undefined
    : view === 'three' ? { ...namingView, kinds: [...namingView.kinds, music] } : namingView);
</script>

<Shell path="/settings" kinds={view === 'three' ? ['tv', 'movie', 'music'] : ['tv', 'movie']}>
  <ImportNamingView view={data} loading={view === 'loading'} onretry={() => {}}
    error={view === 'error' ? { message: 'The server did not answer.', label: 'Could not load naming' } : undefined} />
</Shell>
