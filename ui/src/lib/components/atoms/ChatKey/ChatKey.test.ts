// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import ChatKey from './ChatKey.svelte';

describe('ChatKey', () => {
  it('is a press button named by its label', () => {
    render(ChatKey, { button: { label: '🔄 Refresh', data: 't:1' } });
    const key = screen.getByRole('button', { name: '🔄 Refresh' });
    expect(key.getAttribute('type')).toBe('button');
    expect(key.classList.contains('over')).toBe(false);
  });

  it('opens an https page in a new tab, named by its label', () => {
    render(ChatKey, { button: { label: 'MusicBrainz', url: 'https://musicbrainz.org/' } });
    const link = screen.getByRole('link', { name: 'Open MusicBrainz' });
    expect(link.getAttribute('href')).toBe('https://musicbrainz.org/');
    expect(link.getAttribute('target')).toBe('_blank');
    expect(link.getAttribute('rel')).toBe('noopener noreferrer');
    expect(link.textContent).toBe('MusicBrainz');
  });

  it('names the arrow key after what it opens', () => {
    render(ChatKey, { button: { label: '↗', url: 'https://www.imdb.com/title/tt1/' } });
    expect(screen.getByRole('link', { name: 'Open the page to check it' })).toBeTruthy();
  });

  it('keeps a key with any other address a press button', () => {
    render(ChatKey, { button: { label: 'Go', url: 'javascript:alert(1)' } });
    expect(screen.queryByRole('link')).toBeNull();
    expect(screen.getByRole('button', { name: 'Go' })).toBeTruthy();
  });

  it('outlines a key over the limit and says so', () => {
    render(ChatKey, { button: { label: 'ℹ️ k7m2' }, over: true });
    expect(screen.getByRole('button', { name: 'ℹ️ k7m2, over the limit' }).classList.contains('over')).toBe(true);
  });

  it('outlines a link key over the limit and says so', () => {
    render(ChatKey, { button: { label: 'IMDb', url: 'https://x/' }, over: true });
    expect(screen.getByRole('link', { name: 'Open IMDb, over the limit' }).classList.contains('over')).toBe(true);
  });
});
