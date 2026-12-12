// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect } from 'vitest';
import { render } from '@testing-library/svelte';
import QualityStep, { qualityStepName } from './QualityStep.svelte';

describe('QualityStep', () => {
  it('shows the quality it has and the cutoff it works towards, without zero scores', () => {
    const { getByRole, container } = render(QualityStep, { current: { quality: 'HDTV-720p', score: 0 }, cutoff: { quality: 'WEBDL-1080p', score: 0 } });
    expect(getByRole('img', { name: 'HDTV-720p, working towards WEBDL-1080p' })).toBeTruthy();
    expect(container.textContent?.replace(/\s+/g, ' ').trim()).toBe('HDTV-720p → WEBDL-1080p');
    expect(container.querySelector('.score')).toBeNull();
  });

  it('shows both scores when either is set', () => {
    const { getByRole, container } = render(QualityStep, { current: { quality: 'WEBDL-1080p', score: 10 }, cutoff: { quality: 'WEBDL-1080p', score: 0 }, size: 'sm' });
    expect(getByRole('img', { name: 'WEBDL-1080p, score 10, working towards WEBDL-1080p, score 0' })).toBeTruthy();
    expect(container.querySelectorAll('.score')).toHaveLength(2);
    expect(container.querySelector('.step.sm')).toBeTruthy();
  });

  it('names a score gap on the cutoff side alone', () => {
    expect(qualityStepName({ quality: 'A', score: 0 }, { quality: 'B', score: 5 })).toBe('A, score 0, working towards B, score 5');
  });
});
