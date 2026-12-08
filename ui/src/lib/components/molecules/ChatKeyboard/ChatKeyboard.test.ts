// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { render, screen, within } from '@testing-library/svelte';
import ChatKeyboard from './ChatKeyboard.svelte';

const limits = { text: 4096, caption: 1024, rowButtons: 2, buttons: 4, dataBytes: 3 };
const rows = [[{ label: 'a' }, { label: 'b' }, { label: 'c' }], [{ label: 'd', data: 'long' }], [{ label: 'e' }, { label: 'f', url: 'https://x/' }]];
const overNames = () => screen.getAllByRole('button').concat(screen.queryAllByRole('link')).filter((k) => k.classList.contains('over')).map((k) => k.textContent);

describe('ChatKeyboard', () => {
  it('is one named group of rows, keys in order', () => {
    const { container } = render(ChatKeyboard, { rows });
    const group = screen.getByRole('group', { name: 'Buttons' });
    expect(container.querySelectorAll('.row').length).toBe(3);
    expect(within(group).getAllByRole('button').map((b) => b.textContent)).toEqual(['a', 'b', 'c', 'd', 'e']);
    expect(within(group).getByRole('link', { name: 'Open f' })).toBeTruthy();
  });

  it('takes another name', () => {
    render(ChatKeyboard, { rows, label: 'Info buttons' });
    expect(screen.getByRole('group', { name: 'Info buttons' })).toBeTruthy();
  });

  it('marks nothing without limits', () => {
    render(ChatKeyboard, { rows });
    expect(overNames()).toEqual([]);
  });

  it('marks a row past the row limit, a key with too much data and keys past the button limit', () => {
    render(ChatKeyboard, { rows, limits });
    expect(overNames()).toEqual(['a, over the limit', 'b, over the limit', 'c, over the limit', 'd, over the limit', 'e, over the limit', 'f']);
  });

  it('shows no keyboard without rows', () => {
    render(ChatKeyboard, { rows: [] });
    expect(screen.queryByRole('group')).toBeNull();
  });
});
