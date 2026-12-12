// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect } from 'vitest';
import { render } from '@testing-library/svelte';
import ClassificationCounts from './ClassificationCounts.svelte';

const text = (el: Element) => el.textContent!.replace(/\s+/g, ' ').trim();

describe('ClassificationCounts', () => {
  it('lists the non-zero counts in a fixed order', () => {
    const { container } = render(ClassificationCounts, { counts: { deferred: 1, acted: 5, ambiguous: 0, 'would-act': 2 } });
    const items = [...container.querySelectorAll('li')].map(text);
    expect(items).toEqual(['5 acted', '2 would act', '1 deferred']);
  });

  it('says nothing was found when every count is zero', () => {
    const { container } = render(ClassificationCounts, { counts: { acted: 0 } });
    expect(text(container)).toBe('Nothing found');
    expect(container.querySelector('li')).toBeNull();
  });

  it('links each count when given a link', () => {
    const { getAllByRole } = render(ClassificationCounts, { counts: { acted: 1, deferred: 2 }, href: (c: string) => `#/x?classification=${c}` });
    expect(getAllByRole('link').map((a) => a.getAttribute('href'))).toEqual(['#/x?classification=acted', '#/x?classification=deferred']);
  });

  it('draws small plain badges when compact', () => {
    const { container } = render(ClassificationCounts, { counts: { acted: 1 }, compact: true });
    expect(container.querySelector('.counts')!.classList.contains('compact')).toBe(true);
  });
});
