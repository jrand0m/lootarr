// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Queue order for the table and the phone cards: the client queue first, then, when the State column is
// sorted, by what the State cell says (A to Z or Z to A) or grouped by activity (downloading, queued,
// errors, the rest). Rows with the same state keep their queue order.
import type { QueueOrder } from './api/types';
import type { SortState } from '../lib/components/organisms/DataTable/DataTable.svelte';
import { vocabulary } from '../lib/status/vocabulary';
import { withOrder, type Ordered } from './downplay';

export interface StateRow { id: string; state: string; paused?: boolean; held?: boolean; downplayed?: boolean }
export type StateGroup = 'downloading' | 'queued' | 'errors' | 'other';

const groupOfState = new Map<string, StateGroup>([
  ['downloading', 'downloading'], ['stalled', 'downloading'], ['queued', 'queued'], ['failed', 'errors'], ['import-blocked', 'errors'],
]);
const groupRank: Record<StateGroup, number> = { downloading: 0, queued: 1, errors: 2, other: 3 };
const stateLabels = new Map(Object.entries(vocabulary.download).map(([k, v]) => [k, v.label]));
const markers = ['paused', 'held', 'downplayed'] as const;

/** The activity group: errors whatever their markers; paused or held otherwise count as other. */
export function stateGroup(r: StateRow): StateGroup {
  const g = groupOfState.get(r.state) || 'other';
  return g !== 'errors' && (r.paused || r.held) ? 'other' : g;
}

/** The State cell as read: the state label (the raw value when unknown), then its markers in shown order. */
export const stateText = (r: StateRow) =>
  [stateLabels.get(r.state) || r.state, ...markers.filter((m) => r[m]).map((m) => vocabulary.downloadModifier[m].label)].join(' ');

/** Rows in client queue order (reversed for the Queue column descending), then sorted by State when that is the column. */
export function queueRows<T extends StateRow>(rows: T[], order: QueueOrder | undefined, clientOf: (r: T) => string, sort: SortState): (T & Ordered)[] {
  const ordered = withOrder(rows, order, clientOf, sort.column === 'position' && sort.direction === 'desc' ? 'desc' : 'asc');
  return sort.column === 'state' ? byState(ordered, sort.direction) : ordered;
}

/** A stable sort, so rows with the same state keep the order they came in. */
function byState<T extends StateRow>(rows: T[], direction: SortState['direction']): T[] {
  if (direction === 'natural') return rows.slice().sort((a, b) => groupRank[stateGroup(a)] - groupRank[stateGroup(b)]);
  const sign = direction === 'desc' ? -1 : 1;
  return rows.slice().sort((a, b) => sign * stateText(a).localeCompare(stateText(b)));
}
