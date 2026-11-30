import { describe, expect, it } from 'vitest';
import { render } from '@testing-library/svelte';
import SourceProgressStrip from './SourceProgressStrip.svelte';

const sources = [
  { id: 'sonarr', name: 'Sonarr', state: 'ok' as const, count: 5000 },
  { id: 'radarr', name: 'Radarr', state: 'ok' as const, count: 691 },
];

describe('SourceProgressStrip', () => {
  it('sums what the sources gave', () => {
    const { container } = render(SourceProgressStrip, { sources, label: 'Sources read', unit: 'objects' });
    expect(container.querySelector('.sum')!.textContent).toBe('2 of 2 answered · 5,691 objects');
    expect(container.querySelector('[role="status"]')!.textContent).toBe('All 2 sources read answered: 5,691 objects');
  });

  it('adds entries of its own to the total and says where they come from', () => {
    const { container } = render(SourceProgressStrip, { sources, label: 'Sources read', unit: 'objects', own: 1, ownLabel: 'lootarr' });
    expect(container.querySelector('.sum')!.textContent).toBe('2 of 2 answered · 5,692 objects (1 from lootarr)');
    expect(container.querySelector('[role="status"]')!.textContent).toBe('All 2 sources read answered: 5,692 objects (1 from lootarr)');
  });
});
