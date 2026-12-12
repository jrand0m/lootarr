// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Calendar paging: how far one step moves and where a week starts. Kept apart from the calendar
// maths the app shell uses, so it loads with the calendar screens only. Pure.

import { addDays, addMonths } from './calendar';

/** The day shown after one step back (-1) or forward (1): a week, a month (its first day) or the agenda's span. */
export function stepPeriod(view: 'week' | 'month' | 'agenda', d: Date, dir: 1 | -1, agendaDays = 14): Date {
  if (view === 'month') return addMonths(d, dir);
  return addDays(d, dir * (view === 'week' ? 7 : agendaDays));
}

type WeekInfo = { firstDay?: number };
type LocaleWithWeek = Intl.Locale & { getWeekInfo?: () => WeekInfo; weekInfo?: WeekInfo };

/** The locale's first day of the week as `Date.getDay()` (0 Sunday … 6 Saturday); Monday when unknown. */
export function firstWeekday(locale: string | undefined = globalThis.navigator?.language): number {
  try {
    const l = new Intl.Locale(locale ?? 'en-GB') as LocaleWithWeek;
    const day = (l.getWeekInfo?.() ?? l.weekInfo)?.firstDay;
    return day ? day % 7 : 1;
  } catch {
    return 1;
  }
}
