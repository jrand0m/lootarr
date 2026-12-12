<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Search › Parse tester (view): paste up to fifty release titles, one per line, and see for each
  how lootarr reads it: the fields it recognised and the ones the title does not say, which custom
  formats match, and how the title scores in each quality profile of its kind. One request per pause
  in typing; the box shows the loading and error states.
-->
<script lang="ts">
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import PropertyList from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import LiveTestBox, { type TestResult } from '../../../lib/components/organisms/LiveTestBox/LiveTestBox.svelte';
  import ProfileScoreTable from '../../../lib/components/organisms/ProfileScoreTable/ProfileScoreTable.svelte';
  import ListPage from '../../../lib/components/templates/ListPage/ListPage.svelte';
  import type { ProfileDoc } from '../../api/types';
  import { MaxTitles, formatChecks, knownFields, profileScores, profilesFor, splitTitles, unknownFields, type TitleReading } from '../../parse';

  interface Props {
    /** The titles in the box (the page link fills the first). */
    value?: string;
    /** Reads the titles. */
    read: (titles: string[]) => Promise<TitleReading[]>;
    profiles: ProfileDoc[];
    /** The box changed: the screen keeps the first title in the page link. */
    onchange?: (text: string) => void;
    /** Readings shown before the first answer (stories). */
    readings?: TitleReading[];
  }
  let { value = $bindable(''), read, profiles, onchange, readings = $bindable([]) }: Props = $props();

  async function test(input: string): Promise<TestResult> {
    onchange?.(input);
    const titles = splitTitles(input);
    const got = await read(titles);
    readings = got;
    const unknown = got.filter((r) => unknownFields(r).length).length;
    return {
      verdict: { matched: unknown === 0, text: `Read ${got.length} ${got.length === 1 ? 'title' : 'titles'}` },
      fields: [{ label: 'Titles with fields not recognised', value: String(unknown) }],
    };
  }
</script>

<ListPage title="Parse tester" description="See how lootarr reads a release title and how it scores in each profile">
  {#snippet body()}
  <LiveTestBox label="Release titles" bind:value {test} rows={4} placeholder="Dockside.2026.1080p.WEB-DL.DDP5.1.H.264-GRP"
    help="One title per line, up to {MaxTitles}. Each pause in typing reads them again." />

  {#each readings as r, i (i)}
    {@const scores = profileScores(r, profilesFor(r, profiles))}
    {@const unknown = unknownFields(r)}
    <section class="reading" aria-labelledby="reading-{i}">
      <h2 id="reading-{i}" class="title" dir="auto">{r.title}</h2>
      <PropertyList label="Read from the title" density="compact" items={knownFields(r).map((f) => ({ key: f.key, label: f.label, value: f.value }))} />
      <p class="unknown">{unknown.length ? `Not in the title: ${unknown.join(', ')}` : 'Every field recognised'}</p>
      {#if r.formats.length}
        <h3>Custom formats</h3>
        <ul class="formats" aria-label="Custom formats of {r.title}">
          {#each formatChecks(r) as f (f.key)}
            <li>
              <StatusBadge label={f.matched ? 'Matches' : 'No match'} icon={f.matched ? 'check-circle' : 'x-circle'} tone={f.matched ? 'ok' : 'neutral'} size="sm" appearance="plain" />
              <span class="fname">{f.name}</span><span class="detail">{f.detail}</span>
            </li>
          {/each}
        </ul>
      {/if}
      <h3>Profiles</h3>
      <ProfileScoreTable {scores} />
    </section>
  {/each}
  {/snippet}
</ListPage>

<style>
  .reading { display: grid; gap: var(--space-3); padding: var(--space-4); border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); background: var(--surface-raised); min-width: 0; }
  .title { margin: 0; font-family: var(--font-mono); font-size: var(--text-md); overflow-wrap: anywhere; unicode-bidi: plaintext; }
  h3 { margin: 0; font-size: var(--text-sm); color: var(--ink-muted); font-weight: var(--weight-medium); }
  .unknown { margin: 0; font-size: var(--text-sm); color: var(--ink-muted); }
  .formats { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--space-1); }
  .formats li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-3); font-size: var(--text-sm); }
  .fname { color: var(--ink); }
  .detail { color: var(--ink-muted); }
</style>
