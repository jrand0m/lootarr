<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Wanted › Calendar: monitored episodes that air and movie releases in the shown week, month or
  agenda, with live status. The view, first day and kinds live in the URL; `t`, ← and → move.
  The calendar itself is a lazy chunk (loadCalendar). Subscribe gives the feed address for a
  phone or desktop calendar app.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Chip from '../../../lib/components/atoms/Chip/Chip.svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import { loadCalendar } from '../../../lib/components/organisms';
  import type { CalendarEvent, CalendarView } from '../../../lib/components/organisms/Calendar/Calendar.svelte';
  import { currentRoute, replaceParams } from '../../../lib/route/hash';
  import { startOfDay } from '../../../lib/format/calendar';
  import { firstWeekday, stepPeriod } from '../../../lib/format/period';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import type { CalendarEntry } from '../../api/types';
  import {
    AGENDA_DAYS, calendarFromParams, calendarToParams, entryPath, keyAction, queryOf, toEvents, windowOf, type CalendarKind, type CalendarState,
  } from '../../calendar';
  import WantedBanners from './WantedBanners.svelte';
  import SubscribeDialog from './SubscribeDialog.svelte';

  const { api, live, status, navigate } = app();
  const all: { kind: CalendarKind; label: string }[] = [{ kind: 'tv', label: 'TV' }, { kind: 'movie', label: 'Movies' }];
  const enabled = $derived(all.map((k) => k.kind).filter((k) => status.data?.enabledKinds?.includes(k) ?? true));
  const narrow = typeof matchMedia === 'function' && matchMedia('(width < 48rem)').matches;
  let s = $state<CalendarState>(calendarFromParams(currentRoute().params, { enabled: ['tv', 'movie'], narrow, today: new Date() }));
  const kinds = $derived(s.kinds.filter((k) => enabled.includes(k)));
  const weekStartsOn = firstWeekday();
  const query = $derived(queryOf(windowOf(s.view, s.date, weekStartsOn)));

  let loadedAt = $state<Date | undefined>();
  const list = new Resource(async (signal) => {
    const r = await api.get<{ items: CalendarEntry[] }>('calendar', query, signal);
    loadedAt = new Date();
    return r.items;
  });
  const events = $derived(toEvents((list.data ?? []).filter((e) => kinds.includes(e.kind))));
  let subscribe = $state(false);

  onMount(() => {
    if (!status.data) void status.load();
    return refetchOn(live, ['grab.sent', 'download.*', 'import.completed', 'item.*', 'file.deleted'], () => void list.load(true), 800);
  });
  $effect(() => {
    void query.from;
    void list.load(true);
  });
  $effect(() => replaceParams(calendarToParams({ ...s, kinds }, enabled)));

  function go(next: Partial<CalendarState>) {
    s = { ...s, ...next };
  }
  function toggle(k: CalendarKind) {
    const on = kinds.includes(k) ? kinds.filter((x) => x !== k) : [...kinds, k];
    go({ kinds: on.length ? on : [k] });
  }
  function onkeydown(e: KeyboardEvent) {
    const a = keyAction(e);
    if (!a || e.defaultPrevented) return;
    e.preventDefault();
    go({ date: a === 'today' ? startOfDay(new Date()) : stepPeriod(s.view, s.date, a === 'prev' ? -1 : 1, AGENDA_DAYS) });
  }
</script>

<svelte:window {onkeydown} />

<div class="page">
  <header class="head">
    <div class="titles">
      <h1>Calendar</h1>
      <p class="desc">Episodes that air and movie releases, with what lootarr has of each. Keys: T today, ← and → step.</p>
    </div>
    <div class="actions">
      {#if enabled.length > 1}
        <span class="kinds" role="group" aria-label="Show kinds">
          {#each all.filter((k) => enabled.includes(k.kind)) as k (k.kind)}
            <Chip variant="filter" label={k.label} selected={kinds.includes(k.kind)} onclick={() => toggle(k.kind)} />
          {/each}
        </span>
      {/if}
      <Button icon="calendar" onclick={() => (subscribe = true)}>Subscribe</Button>
    </div>
  </header>

  <WantedBanners connection={live.connection} {loadedAt} />

  {#if list.error && !list.data}
    <ErrorState title="Couldn't load the calendar" code={list.error.label} onretry={list.retry} level={2}>{list.error.message}</ErrorState>
  {:else}
    {#await loadCalendar()}
      <div aria-busy="true" aria-label="Loading"><Skeleton shape="block" height="18rem" /></div>
    {:then Calendar}
      <Calendar {events} view={s.view} date={s.date} {weekStartsOn} agendaDays={AGENDA_DAYS} loading={list.loading && !list.data} label="Episodes and releases"
        onnavigate={(n: { view: CalendarView; date: Date }) => go(n)} onopen={(e: CalendarEvent) => navigate(entryPath((e as ReturnType<typeof toEvents>[number]).entry))} />
    {/await}
  {/if}
</div>

<SubscribeDialog bind:open={subscribe} />

<style>
  .page { display: grid; gap: var(--space-4); min-width: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: var(--space-3); }
  .titles { display: grid; gap: var(--space-1); min-width: 0; }
  h1 { font-size: var(--text-xl); line-height: var(--leading-tight); }
  .desc { color: var(--ink-muted); font-size: var(--text-md); }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .kinds { display: inline-flex; gap: var(--space-1); }
</style>
