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

describe('SourceProgressStrip waits', () => {
  const at = new Date(2026, 10, 30, 14, 5).toISOString();

  it('shows a source waiting for a rate-limit slot as queued until its time, not yet answered', () => {
    const { container, getByText } = render(SourceProgressStrip, {
      sources: [{ id: 'tpb', name: 'The Pirate Bay', state: 'queued' as const, until: at }, ...sources],
      label: 'Indexers',
    });
    expect(getByText('Queued')).toBeTruthy();
    expect(container.querySelector('li.queued .facts')!.textContent).toContain('until 14:05');
    expect(container.querySelector('.sum')!.textContent).toBe('2 of 3 answered · 5,691 results');
  });

  it('counts a source that ended queued or timed out as finished', () => {
    const { container, getByText } = render(SourceProgressStrip, {
      sources: [
        { id: 'tpb', name: 'The Pirate Bay', state: 'queued' as const, until: at, final: true, reason: 'not asked: next slot after the search budget' },
        { id: 'lt', name: 'LinuxTracker', state: 'timeout' as const, reason: 'no answer within 1m0s' },
      ],
      label: 'Indexers',
    });
    expect(getByText('Timed out')).toBeTruthy();
    expect(container.querySelector('.sum')!.textContent).toBe('2 of 2 answered · 0 results · 1 timed out');
    expect(container.querySelector('[role="status"]')!.textContent).toBe('All 2 indexers answered: 0 results, 1 timed out');
  });
});

describe('SourceProgressStrip stored answers', () => {
  const now = Date.parse('2026-12-04T12:00:00Z');
  const stored = [
    { id: 'kn', name: 'Knaben', state: 'ok' as const, count: 12, cachedAt: '2026-12-04T09:00:00Z', final: true },
    { id: 'tz', name: 'Harbour Torrents', state: 'ok' as const, count: 3, final: true },
  ];

  it('says when a stored answer was stored and offers to ask anew', async () => {
    let asked = 0;
    const { container, getByRole } = render(SourceProgressStrip, { sources: stored, label: 'Indexers', now, onrefresh: () => { asked++; } });
    expect(container.querySelector('li:first-child .stored')!.textContent).toMatch(/^stored 3 ?hr?\.? ago$/);
    expect(container.querySelector('li:last-child .stored')).toBeNull();
    getByRole('button', { name: 'Search the indexers again' }).click();
    expect(asked).toBe(1);
  });

  it('offers nothing while sources still answer, without stored answers or without a handler', () => {
    const running = [...stored, { id: 'x', name: 'Other', state: 'running' as const }];
    for (const props of [
      { sources: running, label: 'Indexers', now, onrefresh: () => {} },
      { sources: stored.map((s) => ({ ...s, cachedAt: undefined })), label: 'Indexers', now, onrefresh: () => {} },
      { sources: stored, label: 'Indexers', now },
    ]) {
      const { queryByRole, unmount } = render(SourceProgressStrip, props);
      expect(queryByRole('button')).toBeNull();
      unmount();
    }
  });
});
