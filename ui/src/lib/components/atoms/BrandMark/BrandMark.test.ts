// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { render } from '@testing-library/svelte';
import { describe, expect, it } from 'vitest';
import BrandMark from './BrandMark.svelte';
import { markRuns, markSea } from './marks';

describe('BrandMark', () => {
  it('is decorative unless it carries a label', () => {
    const { container } = render(BrandMark);
    const svg = container.querySelector('svg')!;
    expect(svg.getAttribute('aria-hidden')).toBe('true');
    expect(svg.getAttribute('role')).toBeNull();
  });

  it('names the app when it stands alone', () => {
    const { getByRole } = render(BrandMark, { label: 'lootarr' });
    expect(getByRole('img', { name: 'lootarr' })).toBeTruthy();
  });

  it('draws the sea and every pixel run at the asked size', () => {
    const { container } = render(BrandMark, { size: '32px' });
    const svg = container.querySelector('svg')!;
    expect(svg.style.width).toBe('32px');
    expect(svg.querySelector('rect')!.getAttribute('fill')).toBe(markSea);
    expect(svg.querySelectorAll('path')).toHaveLength(markRuns.length);
  });
});
