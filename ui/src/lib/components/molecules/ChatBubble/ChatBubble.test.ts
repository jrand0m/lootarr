// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import ChatBubble from './ChatBubble.svelte';

const lines = [[{ text: '📺 ' }, { text: 'The Expanse S03', style: 'bold' as const }], [], [{ text: 'p4xw', style: 'code' as const }]];

describe('ChatBubble', () => {
  it('shows one paragraph per line, spans in order, an empty line kept', () => {
    const { container } = render(ChatBubble, { lines });
    const paragraphs = [...container.querySelectorAll('p')].map((p) => p.textContent);
    expect(paragraphs).toEqual(['📺 The Expanse S03', '', 'p4xw']);
    expect(container.querySelector('strong')?.textContent).toBe('The Expanse S03');
    expect(container.querySelector('code')?.textContent).toBe('p4xw');
  });

  it('is a text message without a photo', () => {
    const { container } = render(ChatBubble, { lines });
    expect(container.querySelector('.bubble')?.classList.contains('photo')).toBe(false);
    expect(screen.queryByRole('img')).toBeNull();
  });

  it('leads with the picture and makes the lines its caption', () => {
    const { container } = render(ChatBubble, { lines, photo: { source: null, title: 'The Expanse', kind: 'tv' } });
    expect(container.querySelector('.bubble')?.classList.contains('photo')).toBe(true);
    expect(screen.getByRole('img', { name: 'The Expanse' })).toBeTruthy();
    expect(container.querySelector('.picture + .caption')).toBeTruthy();
    expect(container.querySelector('.poster')).toBeTruthy();
  });

  it('shows an album cover square', () => {
    const { container } = render(ChatBubble, { lines, photo: { title: 'OK Computer', kind: 'music' } });
    expect(container.querySelector('.cover')).toBeTruthy();
  });
});
