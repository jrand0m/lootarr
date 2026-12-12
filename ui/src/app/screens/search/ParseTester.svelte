<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Search › Parse tester (routed): reads the titles through the format test, scores them in the
  quality profiles and keeps the first title in the page link (`?title=`), so "Show parse" from a
  release opens here with that title read.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { currentRoute, replaceParams } from '../../../lib/route/hash';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import type { ProfileRow } from '../../api/types';
  import { titleParam, withTitleParam, type TitleReading } from '../../parse';
  import ParseTesterView from './ParseTesterView.svelte';

  const { api } = app();
  const profiles = new Resource((s) => api.list<ProfileRow>('qualityprofiles', undefined, s));
  let value = $state(titleParam(currentRoute().params));

  onMount(() => void profiles.load());

  async function read(titles: string[]): Promise<TitleReading[]> {
    const r = await api.post<{ results: TitleReading[] }>('customformats/test', { titles });
    return r.results ?? [];
  }
</script>

<ParseTesterView bind:value {read} profiles={profiles.data ?? []} onchange={(text) => replaceParams(withTitleParam(currentRoute().params, text))} />
