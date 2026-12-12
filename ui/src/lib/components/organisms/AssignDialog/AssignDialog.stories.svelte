<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import AssignDialog from './AssignDialog.svelte';
  import { ambiguousOptions, movieOptions, noMatchOptions, tvOptions } from '../../../storybook/assign-fixtures';
  import type { AssignResult } from '../../../assign/model';
  const assigned = (id: number): Promise<AssignResult> => Promise.resolve({ id, status: 'assigned', links: [], message: 'Filed under “tv” and linked to 10 items; import started' });
  const unnamed = (id: number): Promise<AssignResult> => Promise.resolve({ id, status: 'needs-confirmation', links: [], message: 'The release name does not name everything you picked; confirm to link it anyway' });
  const refused = (id: number): Promise<AssignResult> => Promise.resolve({ id, status: 'failed', links: [], message: 'category: not supported by this client' });
  const { Story } = defineMeta({ title: 'Organisms/AssignDialog', component: AssignDialog, tags: ['autodocs'],
    args: { open: true, modal: false, options: tvOptions, onsubmit: (s) => assigned(s.target.id) } });
</script>

<Story name="Series named by the release" />
<Story name="Series, phone" globals={{ viewport: { value: 'phone', isRotated: false } }} />
<Story name="Movie in another app's category" args={{ options: movieOptions }} />
<Story name="Two movies match: pick one" args={{ options: ambiguousOptions, onsubmit: (s) => unnamed(s.target.id) }} />
<Story name="Nothing matches: leave unlinked" args={{ options: noMatchOptions }} />
<Story name="Kind in shadow mode" args={{ options: { ...noMatchOptions, kind: 'music' } }} />
<Story name="Client refuses (press Assign)" args={{ options: movieOptions, onsubmit: (s) => refused(s.target.id) }} />
<Story name="Searching" args={{ options: { ...movieOptions, candidates: [] }, searching: true }} />
<Story name="Loading" args={{ options: undefined }} />
<Story name="Load failed" args={{ options: undefined, loadError: 'The server did not answer' }} />
<Story name="Dark" args={{ options: tvOptions }} globals={{ theme: 'dark' }} />
