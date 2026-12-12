<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): the shipped work page of Library › Books with invented editions, files and search results. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import WorkDetailView from '../app/screens/library/WorkDetailView.svelte';
  import Drawer from '../lib/components/organisms/Drawer/Drawer.svelte';
  import ReleaseResults from '../lib/components/organisms/ReleaseResults/ReleaseResults.svelte';
  import type { BookWorkDetail } from '../app/api/types';
  import { docksideDecisions, kinds } from '../lib/storybook/fixtures';
  import { sortOptions } from '../app/interactive.svelte';
  import { glassDetail, saltDetail } from '../lib/storybook/book-fixtures';

  interface Props { view?: 'ebook' | 'audiobook' | 'noEditions' | 'stale' | 'results' | 'localEdition' | 'merge' }
  let { view = 'ebook' }: Props = $props();

  const detail = $derived<BookWorkDetail>(view === 'noEditions' ? saltDetail : view === 'stale' ? { ...glassDetail, stale: true } : glassDetail);
  // svelte-ignore state_referenced_locally
  let tab = $state(view === 'audiobook' ? 'audiobook' : view === 'noEditions' || view === 'localEdition' || view === 'stale' ? 'editions' : 'ebook');
  // svelte-ignore state_referenced_locally
  let open = $state(view === 'results');
</script>

{#snippet drawer()}
  <Drawer bind:open title="Interactive search" subtitle="Glass Rivers – Ebook" size="lg">
    <ReleaseResults items={docksideDecisions.map((d, i) => ({ key: String(i), decision: d }))} sort="automation" {sortOptions} />
  </Drawer>
{/snippet}

<Shell path="/library/books" kinds={[...kinds, 'book']}>
  <WorkDetailView {detail} bind:tab adding={view === 'localEdition'} addErrors={view === 'localEdition' ? { isbn: 'The ISBN checksum does not match.' } : {}}
    {drawer} onaddedition={async () => undefined} merging={view === 'merge'} onmerge={async () => undefined}
    mergeTargets={[{ value: '2', label: 'Salt Engines (2003)' }, { value: '3', label: 'The Glass Rivers Omnibus (2010)' }]} />
</Shell>
