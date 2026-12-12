<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import Calendar, { type CalendarEvent } from './Calendar.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';

  const now = new Date(2026, 10, 22, 14, 5);
  const at = (day: number, h: number, m = 0) => new Date(2026, 10, day, h, m);
  const events: CalendarEvent[] = [
    { id: 'e1', title: 'The Long Haul', detail: 'S02E03', kind: 'tv', at: at(16, 21), status: { family: 'item', value: 'cutoff-met' } },
    { id: 'e2', title: 'Quay Lights', detail: 'Digital release', kind: 'movie', at: at(17, 0), status: { family: 'item', value: 'missing' } },
    { id: 'e3', title: 'Night Shift', detail: 'S05E10', kind: 'tv', at: at(18, 22), status: { family: 'item', value: 'queued' } },
    { id: 'e4', title: 'Salt Road', detail: 'Album', kind: 'music', at: at(20, 0), status: { family: 'item', value: 'cutoff-unmet' } },
    { id: 'e5', title: 'The Long Haul', detail: 'S02E04', kind: 'tv', at: at(23, 21), status: { family: 'item', value: 'not-available' } },
    { id: 'e6', title: 'Northern Crossing', detail: 'S01E01', kind: 'tv', at: at(23, 22), status: { family: 'item', value: 'not-available' } },
    { id: 'e7', title: 'Iron Tide', detail: 'S03E07', kind: 'tv', at: at(23, 23), status: { family: 'item', value: 'not-available' } },
    { id: 'e8', title: 'Harbour Watch', detail: 'S01E02', kind: 'tv', at: at(23, 23, 30), status: { family: 'item', value: 'not-available' } },
    { id: 'e9', title: 'Pilot Signal', detail: 'Vol. 4', kind: 'book', at: at(26, 9), status: { family: 'item', value: 'not-available' } },
    { id: 'e10', title: 'Grey Manifest', detail: 'Cinema release', kind: 'movie', at: at(22, 18), status: { family: 'item', value: 'not-available' } },
    { id: 'e11', title: 'Night Shift', detail: 'S05E09', kind: 'tv', at: at(11, 22), status: { family: 'item', value: 'cutoff-met' } },
    { id: 'e12', title: 'Low Water', detail: 'S01E08', kind: 'tv', at: at(4, 20), status: { family: 'item', value: 'cutoff-met' } },
  ];

  const releases: CalendarEvent[] = [
    { id: 'r1', title: 'Quay Lights', detail: 'Digital release', kind: 'movie', at: new Date(2026, 10, 17), allDay: true, status: { family: 'item', value: 'missing' } },
    { id: 'r2', title: 'Grey Manifest', detail: 'In cinemas', kind: 'movie', at: new Date(2026, 10, 19), allDay: true, status: { family: 'item', value: 'not-available' } },
    { id: 'r3', title: 'Grey Manifest', detail: 'Physical release', kind: 'movie', at: new Date(2026, 10, 21), allDay: true, status: { family: 'item', value: 'not-available' } },
    { id: 'r4', title: 'Night Shift', detail: 'S05E10', kind: 'tv', at: at(19, 22), status: { family: 'item', value: 'queued' } },
  ];
  const drop: CalendarEvent[] = Array.from({ length: 8 }, (_, i) => ({
    id: `d${i}`, title: 'Harbour Watch', detail: `S02E0${i + 1}`, kind: 'tv' as const, at: at(20, 8), status: { family: 'item', value: 'not-available' },
  }));

  const { Story } = defineMeta({
    title: 'Organisms/Calendar',
    component: Calendar,
    tags: ['autodocs'],
    args: { events, view: 'week', date: now, now },
  });
</script>

<Story name="Playground" />

<Story name="Views" asChild>
  <ThemePair>
    <Row label="Week"><div style="width: 100%"><Calendar {events} view="week" date={now} {now} /></div></Row>
    <Row label="Month, with a busy day"><div style="width: 100%"><Calendar {events} view="month" date={now} {now} /></div></Row>
    <Row label="Agenda"><div style="width: 100%"><Calendar {events} view="agenda" date={now} {now} /></div></Row>
  </ThemePair>
</Story>

<Story name="States" asChild>
  <ThemePair>
    <Row label="Loading"><div style="width: 100%"><Calendar events={[]} view="week" date={now} {now} loading /></div></Row>
    <Row label="Empty week"><div style="width: 100%"><Calendar events={[]} view="week" date={now} {now} /></div></Row>
    <Row label="Empty agenda"><div style="width: 100%"><Calendar events={[]} view="agenda" date={now} {now} /></div></Row>
  </ThemePair>
</Story>

<Story name="All-day releases" asChild>
  <ThemePair>
    <Row label="Week: release dates show no time"><div style="width: 100%"><Calendar events={releases} view="week" date={now} {now} /></div></Row>
    <Row label="Agenda"><div style="width: 100%"><Calendar events={releases} view="agenda" date={at(16, 0)} {now} agendaDays={7} /></div></Row>
  </ThemePair>
</Story>

<Story name="Season drop" asChild>
  <ThemePair>
    <Row label="Month: eight episodes on one day, the rest behind “5 more”"><div style="width: 100%"><Calendar events={drop} view="month" date={now} {now} /></div></Row>
    <Row label="Agenda on that day"><div style="width: 100%"><Calendar events={drop} view="agenda" date={at(20, 0)} {now} agendaDays={1} /></div></Row>
  </ThemePair>
</Story>
