// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent } from '@testing-library/svelte';
import MatchCandidates, { candidateKey, linksOf } from './MatchCandidates.svelte';
import { harbourLights, harbourMaster, movieCandidates } from '../../../storybook/assign-fixtures';

describe('MatchCandidates', () => {
  it('lists candidates with the name tag and picks one', async () => {
    const onchange = vi.fn();
    const { getByRole, getAllByText } = render(MatchCandidates, { candidates: movieCandidates, onchange });
    expect(getByRole('radiogroup', { name: 'Library item' })).toBeTruthy();
    expect(getAllByText('Named by the release')).toHaveLength(1);
    await fireEvent.click(getByRole('radio', { name: 'Dockside', description: '1987' }));
    expect(onchange).toHaveBeenLastCalledWith('movie:2', []);
  });

  it('opens a picked series with its proposed episodes and lets seasons and episodes change', async () => {
    const onchange = vi.fn();
    const { getByRole, getByText, queryByText } = render(MatchCandidates, { candidates: [harbourLights, harbourMaster], onchange });
    expect(queryByText('Choose episodes')).toBeNull();
    await fireEvent.click(getByRole('radio', { name: 'Harbour Lights' }));
    expect(getByText('S02 · 10 episodes')).toBeTruthy();
    const s1 = getByRole('checkbox', { name: 'Season 1' }) as HTMLInputElement;
    const s2 = getByRole('checkbox', { name: 'Season 2' }) as HTMLInputElement;
    expect([s1.checked, s2.checked]).toEqual([false, true]);
    await fireEvent.click(getByRole('checkbox', { name: 'S02E01 · Pilot' }));
    expect(getByText('S02 · 9 episodes')).toBeTruthy();
    expect(s2.indeterminate).toBe(true);
    await fireEvent.click(s1);
    expect(getByText('S01–S02 · 17 episodes')).toBeTruthy();
    expect(onchange.mock.lastCall![1]).toHaveLength(17);
    expect(onchange.mock.lastCall![1][0]).toBe(7101);
    await fireEvent.click(s1);
    await fireEvent.click(getByRole('checkbox', { name: 'Season 2' }));
    expect(getByText('S02 · 10 episodes')).toBeTruthy();
    await fireEvent.click(getByRole('checkbox', { name: 'Season 2' }));
    expect(getByText('No episodes')).toBeTruthy();
  });

  it('offers leaving it unlinked', async () => {
    const onchange = vi.fn();
    const { getByRole } = render(MatchCandidates, { candidates: movieCandidates, value: 'movie:1', allowNone: true, onchange });
    await fireEvent.click(getByRole('radio', { name: 'Leave it unlinked' }));
    expect(onchange).toHaveBeenLastCalledWith('', []);
  });

  it('works out a pick\'s links', () => {
    expect(candidateKey(harbourLights)).toBe('tv:7');
    expect(linksOf(undefined, [])).toEqual([]);
    expect(linksOf(movieCandidates[0], [])).toEqual([{ kind: 'movie', id: 1 }]);
    expect(linksOf(harbourLights, [7202, 7101])).toEqual([{ kind: 'tv', id: 7101 }, { kind: 'tv', id: 7202 }]);
  });
});
