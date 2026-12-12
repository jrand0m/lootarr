<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import MatchSuggestion, { type MatchCandidate } from './MatchSuggestion.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import type { PickerOption, PickerSearch } from '../AsyncPicker/AsyncPicker.svelte';
  const library: PickerOption[] = [
    { value: 'movie:12', label: 'Dockside (2026)', description: 'Movie', kind: 'movie' },
    { value: 'movie:14', label: 'Dockside Nights (2019)', description: 'Movie', kind: 'movie' },
    { value: 'tv:3', label: 'The Long Haul · S02E03', description: 'Episode', kind: 'tv' },
  ];
  const search: PickerSearch = async (q) => library.filter((o) => o.label.toLowerCase().includes(q.toLowerCase()));
  const high: MatchCandidate = { label: 'Dockside (2026)', href: '#/library/movies/12', kind: 'movie', confidence: 'high', reasons: ['title and year match', 'folder names the movie'] };
  const medium: MatchCandidate = { label: 'Dockside (2026)', href: '#/library/movies/12', kind: 'movie', confidence: 'medium', reasons: ['year is one off (2025)', 'two movies share the title'] };
  const low: MatchCandidate = { label: 'Harbour Lights', href: '#/library/music/4', kind: 'music', confidence: 'low', reasons: ['only the album folder matches'] };
  const episodes: MatchCandidate = { label: 'The Long Haul · S02E03–E04', href: '#/library/tv/3', kind: 'tv', confidence: 'high', reasons: ['series folder and episode numbers match'] };
  const { Story } = defineMeta({ title: 'Molecules/MatchSuggestion', component: MatchSuggestion, tags: ['autodocs'], args: { suggestion: high, search } });
</script>

<Story name="Playground" />

<Story name="All states" asChild>
  <ThemePair>
    <Row label="High"><MatchSuggestion suggestion={high} {search} /></Row>
    <Row label="Medium with reasons (hover the badge)"><MatchSuggestion suggestion={medium} alternatives={1} {search} /></Row>
    <Row label="Low"><MatchSuggestion suggestion={low} {search} /></Row>
    <Row label="No match"><MatchSuggestion {search} /></Row>
    <Row label="Several episodes"><MatchSuggestion suggestion={episodes} {search} /></Row>
    <Row label="Replaces current file"><MatchSuggestion suggestion={{ ...high, hasFile: true }} {search} /></Row>
    <Row label="Changed by hand"><MatchSuggestion suggestion={{ ...high, confidence: 'none', reasons: [] }} changed {search} /></Row>
    <Row label="Read-only (shadow mode)"><MatchSuggestion suggestion={high} readonly {search} /></Row>
  </ThemePair>
</Story>

<Story name="Keyboard" asChild>
  <ThemePair>
    <Row label="Tab to Change, Enter opens the picker, Escape twice returns to Change"><MatchSuggestion suggestion={medium} alternatives={2} {search} /></Row>
  </ThemePair>
</Story>

<Story name="Dark" globals={{ theme: 'dark' }} args={{ suggestion: { ...medium, hasFile: true }, alternatives: 2 }} />
