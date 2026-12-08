// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import TelegramMessage from './TelegramMessage.svelte';
import { fixtureNamed, parseFixture } from '../../../../telegram/fixtures';

describe('TelegramMessage', () => {
  it('shows the bubble, the keyboard and the limits of a golden message', () => {
    const fixture = fixtureNamed('status--mixed');
    const { container } = render(TelegramMessage, { fixture });
    expect(container.querySelectorAll('p').length).toBe(fixture.message.lines.length);
    expect(screen.getAllByRole('button').map((b) => b.textContent)).toEqual(fixture.message.buttons!.flat().map((b) => b.label));
    expect(screen.getAllByRole('meter').length).toBe(4);
    expect(screen.queryByText('Over')).toBeNull();
  });

  it('flags a message built over the button limits, key by key', () => {
    const { container } = render(TelegramMessage, { fixture: fixtureNamed('status--breach-buttons') });
    expect(screen.getAllByText('Over').length).toBeGreaterThan(0);
    expect(container.querySelectorAll('.key.over').length).toBeGreaterThan(0);
  });

  it('shows the picture by its name, as the kind tile', () => {
    const fixture = parseFixture({
      type: 'item', sample: 'movie', family: 'text', title: 'Item · a movie', breach: false,
      limits: { text: 4096, caption: 1024, rowButtons: 8, buttons: 100, dataBytes: 64 },
      message: { lines: [[{ text: '◉ Dockside (2026)', style: 'bold' }]], photo: { source: 'https://example.org/p.jpg' } },
    }, 'item.json');
    render(TelegramMessage, { fixture });
    expect(screen.getByRole('img', { name: 'Dockside (2026)' })).toBeTruthy();
    expect(document.querySelector('img')).toBeNull();
    expect(screen.getByRole('meter', { name: 'Caption characters' })).toBeTruthy();
    expect(screen.queryByRole('group')).toBeNull();
  });
});
