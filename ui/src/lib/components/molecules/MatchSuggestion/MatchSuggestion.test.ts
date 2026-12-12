// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent, within } from '@testing-library/svelte';
import MatchSuggestion from './MatchSuggestion.svelte';

const search = vi.fn(async () => [{ value: 'movie:12', label: 'Dockside (2026)' }]);
const dockside = { label: 'Dockside (2026)', href: '#/library/movies/12', confidence: 'high' as const, reasons: ['title and year match'] };

describe('MatchSuggestion', () => {
  it('links the suggested item and shows its confidence with the reasons as hint', () => {
    const { getByRole, container } = render(MatchSuggestion, { suggestion: dockside, search });
    expect(getByRole('link', { name: 'Dockside (2026)' }).getAttribute('href')).toBe('#/library/movies/12');
    const badge = container.querySelector('.badge')!;
    expect(badge.textContent).toContain('High');
    expect(badge.getAttribute('title')).toBe('title and year match');
    expect(container.textContent).not.toContain('Replaces the current file');
  });

  it('warns when adopting replaces a file and counts other candidates', () => {
    const { container } = render(MatchSuggestion, { suggestion: { ...dockside, confidence: 'medium', reasons: [], hasFile: true }, alternatives: 2, search });
    expect(container.textContent).toContain('Replaces the current file');
    expect(container.textContent).toContain('+2 more');
    expect(container.querySelector('.badge')!.getAttribute('title')).toBe('Likely; check before adopting');
  });

  it('offers to pick an item when nothing matches', () => {
    const { getByRole, container } = render(MatchSuggestion, { search });
    expect(container.textContent).toContain('No match');
    expect(getByRole('button', { name: 'Pick an item' })).toBeTruthy();
  });

  it('opens the picker on Change, hands the pick over and closes', async () => {
    const onchange = vi.fn();
    const { getByRole, findByRole, queryByRole } = render(MatchSuggestion, { suggestion: dockside, search, onchange });
    await fireEvent.click(getByRole('button', { name: 'Change' }));
    const input = getByRole('combobox');
    expect(document.activeElement).toBe(input);
    await fireEvent.input(input, { target: { value: 'Dock' } });
    await fireEvent.click(await findByRole('option', { name: /Dockside/ }));
    expect(onchange).toHaveBeenCalledWith({ value: 'movie:12', label: 'Dockside (2026)' });
    expect(queryByRole('combobox')).toBeNull();
  });

  it('returns focus to Change when Escape closes the picker', async () => {
    const { getByRole, queryByRole } = render(MatchSuggestion, { suggestion: dockside, search });
    const change = getByRole('button', { name: 'Change' });
    await fireEvent.click(change);
    await fireEvent.keyDown(getByRole('combobox'), { key: 'Escape' });
    await fireEvent.keyDown(getByRole('combobox'), { key: 'Escape' });
    expect(queryByRole('combobox')).toBeNull();
    expect(document.activeElement).toBe(getByRole('button', { name: 'Change' }));
  });

  it('shows a hand-picked target and offers no change when read-only', () => {
    const changed = render(MatchSuggestion, { suggestion: dockside, changed: true, search });
    expect(changed.container.textContent).toContain('Picked by you');
    const ro = render(MatchSuggestion, { suggestion: dockside, readonly: true, search });
    expect(within(ro.container).queryByRole('button', { name: 'Change' })).toBeNull();
  });
});
