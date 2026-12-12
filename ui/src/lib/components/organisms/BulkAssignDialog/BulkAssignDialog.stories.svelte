<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import BulkAssignDialog from './BulkAssignDialog.svelte';
  import { bulkApplied, bulkDownloads, bulkPreview, kinds } from '../../../storybook/assign-fixtures';
  const preview = () => Promise.resolve(bulkPreview);
  const apply = () => Promise.resolve(bulkApplied);
  const { Story } = defineMeta({ title: 'Organisms/BulkAssignDialog', component: BulkAssignDialog, tags: ['autodocs'],
    args: { open: true, modal: false, downloads: bulkDownloads, kinds, kind: 'movie', onpreview: preview, onapply: apply, onreview: () => {} } });
</script>

<Story name="Preview (press Assign for the outcome)" />
<Story name="Preview, phone" globals={{ viewport: { value: 'phone', isRotated: false } }} />
<Story name="Outcome" args={{ onpreview: apply, onapply: apply }} />
<Story name="Kind that cannot be used" args={{ kind: 'book' }} />
<Story name="Preview failed" args={{ onpreview: () => Promise.reject(new Error('The server did not answer')) }} />
<Story name="Loading" args={{ onpreview: () => new Promise(() => {}) }} />
<Story name="Dark" globals={{ theme: 'dark' }} />
