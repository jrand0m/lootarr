<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): the shipped add author / add book dialog over Library › Books with fixture lookups. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import AddBookDialog from '../app/screens/library/AddBook.svelte';
  import type { BookLookup } from '../app/api/types';
  import { kinds } from '../lib/storybook/fixtures';
  import { authorLookup, bookProfiles, bookRoots, isbnLookup, ownedLookup } from '../lib/storybook/book-fixtures';

  interface Props { view?: 'authors' | 'isbn' | 'owned' | 'noProvider' | 'providerError' | 'errors' }
  let { view = 'authors' }: Props = $props();

  const answers: Record<string, BookLookup> = { authors: authorLookup, isbn: isbnLookup, owned: ownedLookup, errors: authorLookup };
  async function lookup(): Promise<BookLookup> {
    if (view === 'noProvider') throw { code: 'no_metadata', label: 'HTTP 503 · no_metadata', message: 'No book metadata source is configured.' };
    if (view === 'providerError') throw { code: 'upstream', label: 'HTTP 502 · upstream', message: 'Open Library did not answer in time.' };
    return answers[view];
  }
  const mode = $derived(view === 'isbn' || view === 'owned' ? 'book' : 'author');
  const term = $derived(view === 'isbn' || view === 'owned' ? '978-0-306-40615-7' : 'Ada Quill');
</script>

<Shell path="/library/books" kinds={[...kinds, 'book']}>
  <p>Library › Books</p>
</Shell>
<AddBookDialog {mode} {term} profiles={bookProfiles} roots={bookRoots} {lookup} submit={async () => '/library/books/1'} onclose={() => {}}
  errors={view === 'errors' ? { rootFolder: 'lootarr cannot write to /data/books.', formats: 'Choose ebook, audiobook or both.' } : {}} />
