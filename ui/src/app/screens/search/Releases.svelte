<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Search › Releases (routed): runs the search the page URL names on arrival, streams each new one,
  stops it on leave, and grabs a result for the library item the owner picks through that kind's
  own grab path. The toast after a grab offers the queue (or the history in shadow mode).
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { overrideLevel, type DecisionReason } from '../../../lib/components/organisms/DecisionPanel/DecisionPanel.svelte';
  import type { PickerOption } from '../../../lib/components/molecules/AsyncPicker/AsyncPicker.svelte';
  import type { SearchRow } from '../../../lib/components/organisms/ReleaseSearchTable/ReleaseSearchTable.svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import type { IndexerRow } from '../../api/types';
  import { parseLink } from '../../parse';
  import { dialogAnswer, fromOption, grabToast, kindOptions, readQuery, ReleaseSearch, type GrabAnswer } from '../../search.svelte';
  import ReleasesView from './ReleasesView.svelte';

  const { api, toasts, status, navigate } = app();
  const search = new ReleaseSearch(api);
  const indexerRows = new Resource((s) => api.list<IndexerRow>('indexers', undefined, s));
  let query = $state(readQuery());
  const answers = new Map<string, GrabAnswer>();
  const answerKey = (row: SearchRow, item: PickerOption) => `${row.release.id} ${item.value}`;

  onMount(() => {
    void indexerRows.load();
    void search.run($state.snapshot(query));
    return () => search.stop();
  });

  const kinds = $derived(kindOptions(status?.data?.enabledKinds ?? ['movie', 'tv', 'music']));
  const indexers = $derived((indexerRows.data ?? []).map((r) => ({ value: r.key, label: r.name })));

  async function decide(row: SearchRow, item: PickerOption) {
    const got = await search.decide(row.release.id, fromOption(item));
    if ('answer' in got) answers.set(answerKey(row, item), got.answer);
    return { answer: dialogAnswer(got), shadow: 'answer' in got && got.answer.mode === 'shadow' };
  }

  async function ongrab(row: SearchRow, item: PickerOption, overridden: DecisionReason[]): Promise<boolean> {
    const answer = answers.get(answerKey(row, item));
    if (!answer) return false;
    const outcome = await search.grab(answer, overrideLevel(overridden) === 'confirm');
    toasts.push(grabToast(outcome, row.release.title, (path) => navigate(path)));
    return outcome.outcome === 'sent' || outcome.outcome === 'shadowed';
  }
</script>

<ReleasesView {query} status={search.status} rows={search.rows} sources={search.sources} failures={search.failures} streaming={search.streaming}
  error={search.error?.message} truncated={search.summary?.truncated} {kinds} {indexers} onsearch={(q) => { query = q; void search.run(q); }}
  suggest={(row, text) => search.suggest(row.release.title, text, query.kind)} {decide} {ongrab}
  parseHref={(row) => parseLink(row.release.title)} />
