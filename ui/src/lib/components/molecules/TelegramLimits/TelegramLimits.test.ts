// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import TelegramLimits from './TelegramLimits.svelte';

const limits = { text: 4096, caption: 1024, rowButtons: 8, buttons: 100, dataBytes: 64 };
const message = { lines: [[{ text: '🟢 31 downloading', style: 'bold' as const }]], buttons: [[{ label: '🔄 Refresh', data: 't:F3GSTHN6OGNDQFKR' }]] };

describe('TelegramLimits', () => {
  it('shows a meter per limit, counted as the bot counts', () => {
    render(TelegramLimits, { message, limits });
    const meters = screen.getAllByRole('meter');
    expect(meters.map((m) => [m.getAttribute('aria-label'), m.getAttribute('aria-valuetext')])).toEqual([
      ['Characters', '17 of 4,096'],
      ['Most buttons in a row', '1 of 8 · 1 row'],
      ['Buttons', '1 of 100'],
      ['Largest button data', '18 of 64 bytes'],
    ]);
    expect(screen.queryByText('Over')).toBeNull();
  });

  it('counts a caption against the caption limit', () => {
    render(TelegramLimits, { message: { ...message, photo: { source: 'p' } }, limits });
    expect(screen.getByRole('meter', { name: 'Caption characters' }).getAttribute('aria-valuemax')).toBe('1024');
  });

  it('flags a limit gone over with an Over badge and the danger tone', () => {
    const { container } = render(TelegramLimits, { message: { lines: [[{ text: 'x'.repeat(4097) }]] }, limits });
    expect(screen.getAllByText('Over').length).toBe(1);
    expect(container.querySelectorAll('.meter.error').length).toBe(1);
    expect(screen.getByRole('meter', { name: 'Characters' }).getAttribute('aria-valuetext')).toBe('4,097 of 4,096');
  });
});
