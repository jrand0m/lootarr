<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Search › Releases in each of its states, with the grab dialog. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import ReleasesView from '../app/screens/search/ReleasesView.svelte';
  import type { SearchQuery, SearchStatus } from '../app/search.svelte';
  import type { DialogAnswer } from '../lib/components/organisms/GrabItemDialog/GrabItemDialog.svelte';
  import { acceptedDecision, searchNow, searchRows, searchSources, suggestions } from '../lib/storybook/search-fixtures';

  type State = 'idle' | 'searching' | 'partial' | 'failed' | 'noIndexers' | 'kind' | 'grab';
  let { view = 'partial' }: { view?: State } = $props();

  const query = (over: Partial<SearchQuery> = {}): SearchQuery => ({ q: 'Dockside 2026', kind: '', indexers: [], cats: [], ...over });
  const failed = searchSources.filter((s) => s.state === 'failed' || s.state === 'timeout');
  const searching = searchSources.map((s) => (s.id === 'harbour' || s.id === 'olddock' ? s : { ...s, state: 'pending' as const, final: false, reason: undefined, until: undefined }));
  const views: Record<State, { query: SearchQuery; status: SearchStatus; rows: typeof searchRows; sources: typeof searchSources; streaming?: boolean }> = {
    idle: { query: query({ q: '' }), status: 'idle', rows: [], sources: [] },
    searching: { query: query(), status: 'results', rows: searchRows.slice(0, 2), sources: searching, streaming: true },
    partial: { query: query(), status: 'partial', rows: searchRows, sources: searchSources },
    failed: { query: query(), status: 'error', rows: [], sources: failed },
    noIndexers: { query: query(), status: 'noIndexers', rows: [], sources: [] },
    kind: { query: query({ kind: 'movie', cats: ['2000'] }), status: 'results', rows: searchRows.slice(0, 3), sources: searchSources.slice(0, 2) },
    grab: { query: query(), status: 'results', rows: searchRows, sources: searchSources.slice(0, 2) },
  };
  const v = $derived(views[view]);
  const kinds = [{ value: 'movie', label: 'Movies' }, { value: 'tv', label: 'TV' }, { value: 'music', label: 'Music' }];
  const indexers = [{ value: 'harbour', label: 'Harbour Torrents' }, { value: 'nzbgeek', label: 'NZBgeek' }, { value: 'pier', label: 'Pier Public' }];
  const answer: DialogAnswer = { decision: acceptedDecision };
</script>

<Shell path="/search">
  <ReleasesView query={v.query} status={v.status} rows={v.rows} sources={v.sources} failures={v.sources.filter((s) => s.state === 'failed' || s.state === 'timeout')}
    streaming={v.streaming} {kinds} {indexers} onsearch={() => {}} now={searchNow}
    suggest={async () => suggestions} decide={async () => ({ answer, shadow: false })} ongrab={async () => true}
    parseHref={(r) => `#/search/parse?title=${encodeURIComponent(r.release.title)}`}
    grabbing={view === 'grab' ? { row: searchRows[0], initial: suggestions[0] } : undefined} />
</Shell>
