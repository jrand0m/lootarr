// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent } from '@testing-library/svelte';
import RuleTable, { type RuleRow } from './RuleTable.svelte';

const now = Date.parse('2026-06-01T12:00:00Z');
const rules: RuleRow[] = [
  { id: 'deadrelease', description: 'Gives up a torrent proven to have no seeders', mode: 'dry-run', source: 'default', cap: 5, reversible: false,
    nextRun: now + 30 * 60_000, lastRun: { id: 7, mode: 'dry-run', status: 'finished', startedAt: now - 3_600_000, counts: { 'would-act': 1 } },
    acted24h: 0, runNow: { available: true } },
  { id: 'recyclepurge', description: 'Deletes recycled files older than 7 days', mode: 'off', source: 'stored', stored: { mode: 'off', used: true },
    cap: 0, reversible: false, acted24h: 2, runNow: { available: false, reason: 'This rule is off; set it to dry-run or live to run it.' } },
  { id: 'upgradereplace', description: 'Moves the file an upgrade replaced to the recycle area', mode: 'live', source: 'default', cap: 0,
    reversible: true, trigger: 'when an upgrade replaces a library file', acted24h: 3, runNow: { available: false, reason: 'This rule runs when …' } },
];
const base = { rules, now };
const text = (el: Element | null) => el?.textContent?.replace(/\s+/g, ' ').trim() ?? '';
const row = (c: HTMLElement, i: number) => c.querySelector<HTMLElement>(`[data-index="${i}"]`)!;

describe('RuleTable', () => {
  it('shows what each rule does, its cap, last and next run and recent actions', () => {
    const { container } = render(RuleTable, base);
    const dead = text(row(container, 0));
    expect(dead).toContain('Gives up a torrent proven to have no seeders');
    expect(dead).toContain('deadrelease');
    expect(dead).toContain('1 would act');
    expect(dead).toContain('Runs in 30m');
    expect(text(row(container, 1))).toContain('No cap');
    expect(text(row(container, 2))).toContain('Runs when an upgrade replaces a library file');
    expect(container.querySelector('a[href="#/activity/automation/runs/7"]')).not.toBeNull();
  });

  it('runs a rule from its button or the r key, and explains when it cannot', async () => {
    const onrun = vi.fn();
    const { container, getAllByRole } = render(RuleTable, { ...base, onrun });
    const buttons = getAllByRole('button', { name: 'Run now' }) as HTMLButtonElement[];
    expect(buttons.map((b) => b.getAttribute('aria-disabled'))).toEqual([null, 'true', 'true']);
    await fireEvent.click(buttons[0]);
    expect(onrun).toHaveBeenCalledWith(rules[0]);
    await fireEvent.keyDown(row(container, 0), { key: 'r' });
    expect(onrun).toHaveBeenCalledTimes(2);
    await fireEvent.keyDown(row(container, 1), { key: 'r' });
    expect(onrun).toHaveBeenCalledTimes(2);
    await fireEvent.click(buttons[1]);
    expect(onrun).toHaveBeenCalledTimes(2);
    await fireEvent.pointerEnter(buttons[1]);
    expect(document.body.textContent).toContain('This rule is off; set it to dry-run or live to run it.');
  });

  it('changes a mode and resets a stored one', async () => {
    const onmodechange = vi.fn();
    const onmodereset = vi.fn();
    const { container, getByRole } = render(RuleTable, { ...base, onmodechange, onmodereset });
    await fireEvent.click(row(container, 0).querySelectorAll('[role="radio"]')[2]);
    expect(onmodechange).toHaveBeenCalledWith(rules[0], 'live');
    await fireEvent.click(getByRole('button', { name: 'Back to default' }));
    expect(onmodereset).toHaveBeenCalledWith(rules[1]);
  });

  it('loads a rule’s runs when its row expands', async () => {
    const onexpand = vi.fn();
    const runs = { deadrelease: [{ id: 7, mode: 'dry-run', status: 'interrupted', startedAt: now - 60_000, counts: { deferred: 1 } }] };
    const { getByRole, container } = render(RuleTable, { ...base, onexpand, runs });
    await fireEvent.click(getByRole('button', { name: /Show details for Gives up/ }));
    expect(onexpand).toHaveBeenCalledWith(rules[0]);
    expect(container.textContent).toContain('Interrupted');
    expect(container.textContent).toContain('1 deferred');
  });

  it('compact rows link to the rule’s activity and leave out counts and Run now', () => {
    const { container, queryByRole } = render(RuleTable, { ...base, compact: true });
    expect(container.querySelector('a[href="#/activity/automation?rule=deadrelease"]')).not.toBeNull();
    expect(queryByRole('button', { name: 'Run now' })).toBeNull();
    expect(container.textContent).not.toContain('1 would act');
  });
});
