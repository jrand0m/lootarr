<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): the shipped author page of Library › Books with invented works. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import AuthorDetailView from '../app/screens/library/AuthorDetailView.svelte';
  import type { BookAuthorDetail } from '../app/api/types';
  import { kinds } from '../lib/storybook/fixtures';
  import { quillDetail, quillEmpty, quillWorks, renames } from '../lib/storybook/book-fixtures';

  interface Props { view?: 'years' | 'series' | 'refreshing' | 'future' | 'deleting' | 'rename' | 'localWork' }
  let { view = 'years' }: Props = $props();

  const detail = $derived<BookAuthorDetail>(view === 'refreshing' ? quillEmpty
    : view === 'future' ? { ...quillDetail, works: quillWorks.filter((w) => w.firstYear >= 2013) } : quillDetail);
</script>

<Shell path="/library/books" kinds={[...kinds, 'book']}>
  <AuthorDetailView {detail} group={view === 'series' ? 'series' : 'year'} deleting={view === 'deleting'} renames={view === 'rename' ? renames : undefined}
    addingWork={view === 'localWork'} workErrors={view === 'localWork' ? { title: 'A title is needed.' } : {}} onaddwork={async () => undefined} />
</Shell>
