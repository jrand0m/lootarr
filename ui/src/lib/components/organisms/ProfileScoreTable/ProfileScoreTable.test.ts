// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { render } from '@testing-library/svelte';
import ProfileScoreTable from './ProfileScoreTable.svelte';
import { profileScores } from '../../../storybook/search-fixtures';

const cells = (c: HTMLElement, i: number) => [...c.querySelectorAll(`[data-index="${i}"] td`)].map((td) => td.textContent!.replace(/\s+/g, ' ').trim());
const rowText = (c: HTMLElement, i: number) => cells(c, i).join(' | ');

describe('ProfileScoreTable', () => {
  it('lists each profile with its formats, total and verdicts', () => {
    const { container } = render(ProfileScoreTable, { scores: profileScores });
    expect(cells(container, 0)).toEqual(['HD 1080p', 'Web +25 · HDR +40', '+65', 'Allowed', 'Meets cutoff', 'Accepted']);
  });

  it('names a rejecting format and a score under the minimum', () => {
    const { container } = render(ProfileScoreTable, { scores: profileScores });
    expect(rowText(container, 2)).toContain('Rejected by a format');
    expect(rowText(container, 3)).toContain('Below the minimum score');
  });

  it('says when the quality is outside the profile', () => {
    const { container } = render(ProfileScoreTable, { scores: profileScores });
    expect(rowText(container, 1)).toContain('Not in profile');
    expect(rowText(container, 1)).toContain('No formats');
  });

  it('says there are no profiles', () => {
    const { getByText } = render(ProfileScoreTable, { scores: [] });
    expect(getByText('No profiles to score against')).toBeTruthy();
  });
});
