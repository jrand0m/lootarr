<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import GrabItemDialog, { type DialogAnswer } from './GrabItemDialog.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import { acceptedDecision, confirmDecision, refusedDecision, searchNow, searchRows, suggestions } from '../../../storybook/search-fixtures';
  import type { Decision } from '../DecisionPanel/DecisionPanel.svelte';
  import type { PickerSearch } from '../../molecules/AsyncPicker/AsyncPicker.svelte';

  const release = searchRows[0].release;
  const search: PickerSearch = async (q) => suggestions.filter((s) => s.label.toLowerCase().includes(q.toLowerCase()));
  const answer = (decision: Decision) => async (): Promise<DialogAnswer> => ({ decision });
  const expired = async (): Promise<DialogAnswer> => ({ error: 'The search results expired.', expired: true });
  const ongrab = () => {};
  const base = { open: true, modal: false, release, search, ongrab, now: searchNow, addHref: '#/library/movies/add' };

  const { Story } = defineMeta({ title: 'Organisms/GrabItemDialog', component: GrabItemDialog, tags: ['autodocs'],
    args: { ...base, initial: suggestions[0], decide: answer(acceptedDecision) } });
</script>

<Story name="Playground" />

<Story name="Suggested item accepted" asChild>
  <ThemePair><GrabItemDialog {...base} initial={suggestions[0]} decide={answer(acceptedDecision)} focus="grab" /></ThemePair>
</Story>

<Story name="Rejected (confirm override)" asChild>
  <ThemePair><GrabItemDialog {...base} release={searchRows[2].release} initial={suggestions[0]} decide={answer(confirmDecision)} focus="reasons" /></ThemePair>
</Story>

<Story name="Safety refused" asChild>
  <ThemePair><GrabItemDialog {...base} initial={suggestions[0]} decide={answer(refusedDecision)} /></ThemePair>
</Story>

<Story name="No match (pick or add)" asChild>
  <ThemePair><GrabItemDialog {...base} decide={answer(acceptedDecision)} /></ThemePair>
</Story>

<Story name="Shadow mode" asChild>
  <ThemePair><GrabItemDialog {...base} initial={suggestions[0]} decide={answer(acceptedDecision)} shadow /></ThemePair>
</Story>

<Story name="Book (not supported)" asChild>
  <ThemePair><GrabItemDialog {...base} decide={answer(acceptedDecision)} unsupported="Books can’t be grabbed from Search yet. Add the book in the library and search from there." /></ThemePair>
</Story>

<Story name="Release expired" asChild>
  <ThemePair><GrabItemDialog {...base} initial={suggestions[0]} decide={expired} onresearch={() => {}} /></ThemePair>
</Story>
