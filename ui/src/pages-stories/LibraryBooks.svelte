<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): the shipped Library › Books view with invented authors and in-memory actions. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import AuthorsView from '../app/screens/library/AuthorsView.svelte';
  import { kinds } from '../lib/storybook/fixtures';
  import { authorRows, bookProfiles } from '../lib/storybook/book-fixtures';

  interface Props { view?: 'populated' | 'empty' | 'loading' | 'error' | 'shadow' | 'editing' | 'large' }
  let { view = 'populated' }: Props = $props();

  // svelte-ignore state_referenced_locally
  let rows = $state(view === 'empty' || view === 'loading' || view === 'error' ? [] : authorRows(view === 'large' ? 500 : 12));
  // svelte-ignore state_referenced_locally
  let selected = $state<string[]>(view === 'editing' ? ['1', '3', '4'] : []);
</script>

<Shell path="/library/books" kinds={[...kinds, 'book']}>
  <AuthorsView {rows} profiles={bookProfiles} bind:selected loading={view === 'loading'} shadow={view === 'shadow'} editing={view === 'editing'}
    error={view === 'error' ? { message: 'lootarr could not read the library.', label: 'HTTP 500 · internal' } : undefined}
    onmonitor={(a, on) => (rows = rows.map((r) => (r.id === a.id ? { ...r, monitored: on } : r)))} onmassedit={() => {}} />
</Shell>
