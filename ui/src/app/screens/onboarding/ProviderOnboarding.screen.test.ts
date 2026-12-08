// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import ProviderOnboarding from './ProviderOnboarding.svelte';
import { appContextKey } from '../../context.svelte';
import type { ProviderOffer, ProviderPreview } from '../../api/types';

const offer: ProviderOffer = {
  show: true, showOnEmpty: true, catalogue: [],
  installed: [{
    id: 'directplayprofiles', name: 'Direct-play profiles',
    onboarding: { title: 'Set up quality for the devices you watch on', steps: [
      { title: 'Which devices do you watch on?', description: 'Files will play directly on every device you pick.', fields: ['g1Devices'] },
      { title: 'How big should files be?', description: 'Each size you pick becomes a profile for series and movies.', fields: ['g1Sizes'] },
    ] },
    schema: { fields: [
      { key: 'g1Devices', type: 'list<enum>', label: 'Devices', description: 'Files stay playable on every device you pick.', default: ['any'],
        options: [{ value: 'any', label: 'Any device', exclusive: true }] },
      { key: 'g1Sizes', type: 'list<enum>', label: 'Sizes', description: 'Each size becomes one profile for series and movies.', minItems: 1,
        default: ['medium'], options: [{ value: 'medium', label: 'Medium' }] },
    ] },
  }],
};

const preview: ProviderPreview = {
  planId: 'p', summary: ['1 profile for series and movies: Medium · My devices', '8 rules that keep files playable on Any device'],
  warnings: [], explain: [], plan: { planId: 'p', entries: [{ type: 'profile', key: 'k', localKey: 'g1medium', name: 'Medium · My devices', action: 'create', usedBy: 0 }] },
};

function mount(get: (path: string) => Promise<unknown>) {
  const api = { get: vi.fn(get), post: vi.fn(async () => preview), put: vi.fn(async () => ({})) };
  const ctx = { api, navigate: vi.fn(), toasts: { push: vi.fn() } };
  render(ProviderOnboarding, { context: new Map([[appContextKey, ctx]]) });
  return ctx;
}

/** Occurrences on a wide screen (the wizard's phone-only step line is left out). */
function count(text: string): number {
  const body = document.body.cloneNode(true) as HTMLElement;
  body.querySelectorAll('.count').forEach((e) => e.remove());
  return (body.textContent ?? '').split(text).length - 1;
}

describe('ProviderOnboarding', () => {
  it('says what it is doing while the plugin starts', () => {
    mount(() => new Promise(() => {}));
    expect(screen.getByText(/Starting the plugin/)).toBeTruthy();
  });

  it('says each thing once on a step and in the preview', async () => {
    mount(async () => offer);
    await screen.findByRole('heading', { name: 'Which devices do you watch on?' });
    expect(count('Files will play directly')).toBe(1);
    expect(count('Files stay playable')).toBe(0);
    expect(screen.queryByRole('button', { name: 'Check settings' })).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: 'Continue' }));
    await screen.findByRole('heading', { name: 'How big should files be?' });
    expect(count('How big should files be?')).toBe(2); // the step list and the heading; the field is "Sizes"
    expect(count('becomes a profile')).toBe(1);
    expect(count('becomes one profile')).toBe(0);
    await fireEvent.click(screen.getByRole('button', { name: 'Continue' }));
    await waitFor(() => expect(screen.getByText('1 profile for series and movies: Medium · My devices')).toBeTruthy());
    expect(count('Medium · My devices')).toBe(2); // the summary line and the default choice
    expect(count('in plain words')).toBe(0);
  });
});
