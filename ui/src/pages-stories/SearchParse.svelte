<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Search › Parse tester, empty, with one, fifty or a music title, and failing. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import ParseTesterView from '../app/screens/search/ParseTesterView.svelte';
  import type { TitleReading } from '../app/parse';
  import { profileDocs, titleReadings } from '../lib/storybook/search-fixtures';

  type State = 'empty' | 'one' | 'fifty' | 'music' | 'fromRow' | 'error';
  let { view = 'one' }: { view?: State } = $props();

  const fifty = Array.from({ length: 50 }, (_, i) => ({ ...titleReadings[i % 2], title: `${titleReadings[i % 2].title.replace('FLUX', `GRP${i}`)}` }));
  const inputs: Record<State, TitleReading[]> = {
    empty: [], one: [titleReadings[0]], fifty, music: [titleReadings[2]], fromRow: [titleReadings[1]], error: [titleReadings[0]],
  };
  const shown = $derived(inputs[view]);
  // svelte-ignore state_referenced_locally
  let value = $state(inputs[view].map((r) => r.title).join('\n'));
  async function read(titles: string[]): Promise<TitleReading[]> {
    if (view === 'error') throw new Error('the server did not answer');
    return titles.map((t) => shown.find((r) => r.title === t) ?? { ...titleReadings[0], title: t });
  }
</script>

<Shell path="/search/parse">
  <ParseTesterView bind:value {read} profiles={profileDocs} />
</Shell>
