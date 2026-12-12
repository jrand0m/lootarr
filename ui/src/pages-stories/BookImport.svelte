<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): the shipped manual book import drawer over the queue with invented blocked downloads. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import BookImport, { type UnitChoice } from '../app/screens/library/BookImport.svelte';
  import { kinds } from '../lib/storybook/fixtures';
  import { glassEditions, pendingDifferent, pendingLowConfidence, pendingNoCandidates, quillWorks } from '../lib/storybook/book-fixtures';

  interface Props { view?: 'lowConfidence' | 'parts' | 'different' | 'none' }
  let { view = 'lowConfidence' }: Props = $props();

  const pending = $derived(view === 'different' ? pendingDifferent : view === 'none' ? pendingNoCandidates : pendingLowConfidence);
  const units: UnitChoice[] = quillWorks.flatMap((w) => Object.values(w.units).map((u) => ({
    unitId: u!.unitId, label: `${w.title} – ${u!.format === 'ebook' ? 'Ebook' : 'Audiobook'}`, editions: w.id === 1 ? glassEditions : [],
  })));
</script>

<Shell path="/activity/queue" kinds={[...kinds, 'book']}>
  <p>Activity › Queue</p>
</Shell>
<BookImport {pending} {units} onimport={async () => (view === 'different' ? 'Pick a book of Ada Quill.' : undefined)} />
