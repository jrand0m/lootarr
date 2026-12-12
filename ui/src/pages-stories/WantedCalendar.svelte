<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Wanted › Calendar, with kind chips, live status per entry,
     the stale notice and the subscribe dialog. -->
<script lang="ts">
  import Shell from './Shell.svelte';
  import Button from '../lib/components/atoms/Button/Button.svelte';
  import Chip from '../lib/components/atoms/Chip/Chip.svelte';
  import CopyableValue from '../lib/components/atoms/CopyableValue/CopyableValue.svelte';
  import Banner from '../lib/components/molecules/Banner/Banner.svelte';
  import ErrorState from '../lib/components/molecules/ErrorState/ErrorState.svelte';
  import Calendar, { type CalendarView } from '../lib/components/organisms/Calendar/Calendar.svelte';
  import Dialog from '../lib/components/organisms/Dialog/Dialog.svelte';
  import { calendarEvents, seasonDrop } from '../lib/storybook/wanted-fixtures';

  interface Props {
    view?: CalendarView; date?: Date; kinds?: ('tv' | 'movie')[]; enabled?: ('tv' | 'movie')[]; drop?: boolean;
    empty?: boolean; error?: boolean; loading?: boolean; stale?: boolean; subscribe?: boolean;
  }
  let {
    view = 'week', date = new Date(2026, 10, 22), kinds = ['tv', 'movie'], enabled = ['tv', 'movie'], drop = false,
    empty = false, error = false, loading = false, stale = false, subscribe = false,
  }: Props = $props();
  const now = new Date(2026, 10, 22, 14, 5);
  // svelte-ignore state_referenced_locally
  let open = $state(subscribe);
  // svelte-ignore state_referenced_locally
  const events = empty ? [] : [...calendarEvents, ...(drop ? seasonDrop : [])].filter((e) => kinds.includes(e.kind as 'tv' | 'movie'));
  const labels = { tv: 'TV', movie: 'Movies' };
</script>

<Shell path="/wanted/calendar">
  <div class="page">
    <header class="head">
      <div class="titles">
        <h1>Calendar</h1>
        <p class="desc">Episodes that air and movie releases, with what lootarr has of each. Keys: T today, ← and → step.</p>
      </div>
      <div class="actions">
        {#if enabled.length > 1}
          <span class="kinds" role="group" aria-label="Show kinds">
            {#each enabled as k (k)}<Chip variant="filter" label={labels[k]} selected={kinds.includes(k)} />{/each}
          </span>
        {/if}
        <Button icon="calendar" onclick={() => (open = true)}>Subscribe</Button>
      </div>
    </header>
    {#if stale}<Banner preset="stale">Showing the list from 14:05; live updates are paused.</Banner>{/if}
    {#if error}
      <ErrorState title="Couldn't load the calendar" code="HTTP 503 · unavailable" onretry={() => {}} level={2}>The server did not answer.</ErrorState>
    {:else}
      <Calendar {events} {view} {date} {now} {loading} label="Episodes and releases" />
    {/if}
  </div>

  <Dialog bind:open title="Subscribe to the calendar" description="Add this address to a calendar app to see episodes and releases from a week ago to four weeks ahead.">
    <div class="body">
      <CopyableValue value="https://media.example/lootarr/feed/calendar.ics?apikey=ro_5f1c2e9a7b" label="Calendar address" secret />
      <p>The address carries the read-only assistant key: anyone holding it can read this calendar and look things up the way an assistant can.</p>
      <p>To end every subscription, rotate or revoke that key in Settings › General.</p>
      <p>Apps refresh it on their own schedule, usually every few hours.</p>
    </div>
    {#snippet actions()}
      <Button variant="ghost">Manage the key</Button>
      <Button variant="primary" onclick={() => (open = false)}>Done</Button>
    {/snippet}
  </Dialog>
</Shell>

<style>
  .page { display: grid; gap: var(--space-4); min-width: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: var(--space-3); }
  .titles { display: grid; gap: var(--space-1); min-width: 0; }
  h1 { font-size: var(--text-xl); line-height: var(--leading-tight); }
  .desc { color: var(--ink-muted); font-size: var(--text-md); }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .kinds { display: inline-flex; gap: var(--space-1); }
  .body { display: grid; gap: var(--space-3); }
  .body p { color: var(--ink-muted); font-size: var(--text-sm); line-height: var(--leading-snug); }
</style>
