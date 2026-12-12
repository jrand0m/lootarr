// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, waitFor } from '@testing-library/svelte';
import GrabItemDialog from './GrabItemDialog.svelte';
import { acceptedDecision, confirmDecision, refusedDecision, suggestions } from '../../../storybook/search-fixtures';
import type { Decision } from '../DecisionPanel/DecisionPanel.svelte';

const release = { title: 'Dockside.2026.1080p.WEB-DL.DDP5.1.H.264-FLUX' };
const search = async () => suggestions;
const answer = (decision: Decision) => vi.fn(async () => ({ decision }));
const grabButton = (c: HTMLElement) => c.ownerDocument.querySelector<HTMLButtonElement>('[data-grab]')!;

describe('GrabItemDialog', () => {
  it('decides the suggested item on open and grabs an accepted release', async () => {
    const decide = answer(acceptedDecision);
    const ongrab = vi.fn();
    const { container } = render(GrabItemDialog, { open: true, release, search, initial: suggestions[0], decide, ongrab });
    await waitFor(() => expect(grabButton(container).disabled).toBe(false));
    expect(decide).toHaveBeenCalledWith(suggestions[0]);
    expect(grabButton(container).textContent!.trim()).toBe('Grab');
    await fireEvent.click(grabButton(container));
    expect(ongrab).toHaveBeenCalledWith(suggestions[0], []);
  });

  it('keeps Grab off until an item is picked and offers to add one', () => {
    const { container, getByRole } = render(GrabItemDialog, { open: true, release, search, decide: answer(acceptedDecision), ongrab: () => {}, addHref: '#/library/movies/add' });
    expect(grabButton(container).disabled).toBe(true);
    expect(getByRole('link', { name: 'Add to library' }).getAttribute('href')).toBe('#/library/movies/add');
  });

  it('asks before grabbing a release a confirm rule rejected, naming every overridden reason', async () => {
    const ongrab = vi.fn();
    const { container, getByRole } = render(GrabItemDialog, { open: true, release, search, initial: suggestions[0], decide: answer(confirmDecision), ongrab });
    await waitFor(() => expect(grabButton(container).textContent!.trim()).toBe('Grab anyway…'));
    expect([...container.ownerDocument.querySelectorAll('.overrides li')].map((l) => l.textContent!.trim())).toEqual(confirmDecision.reasons.map((r) => r.message));
    await fireEvent.click(grabButton(container));
    expect(ongrab).not.toHaveBeenCalled();
    await fireEvent.click(getByRole('button', { name: 'Grab anyway' }));
    expect(ongrab).toHaveBeenCalledWith(suggestions[0], confirmDecision.reasons);
  });

  it('offers no override when a safety rule failed', async () => {
    const { container, findByText } = render(GrabItemDialog, { open: true, release, search, initial: suggestions[0], decide: answer(refusedDecision), ongrab: () => {} });
    expect(await findByText('A safety rule failed, so this release can’t be grabbed.')).toBeTruthy();
    expect(grabButton(container)).toBeNull();
  });

  it('says "Would grab" in shadow mode', async () => {
    const { container } = render(GrabItemDialog, { open: true, release, search, initial: suggestions[0], decide: answer(acceptedDecision), ongrab: () => {}, shadow: true });
    await waitFor(() => expect(grabButton(container).textContent!.trim()).toBe('Would grab'));
  });

  it('says a kind has no grab from Search', () => {
    const decide = answer(acceptedDecision);
    const { getByText, container } = render(GrabItemDialog, { open: true, release, search, decide, ongrab: () => {}, unsupported: 'Books can’t be grabbed from Search yet.' });
    expect(getByText('Books can’t be grabbed from Search yet.')).toBeTruthy();
    expect(grabButton(container).disabled).toBe(true);
    expect(decide).not.toHaveBeenCalled();
  });

  it('offers to search again when the results expired', async () => {
    const onresearch = vi.fn();
    const decide = vi.fn(async () => ({ error: 'The search results expired.', expired: true }));
    const { findByRole } = render(GrabItemDialog, { open: true, release, search, initial: suggestions[0], decide, ongrab: () => {}, onresearch });
    await fireEvent.click(await findByRole('button', { name: 'Search again' }));
    expect(onresearch).toHaveBeenCalled();
  });

  it('puts the reasons in view when asked', async () => {
    const { container } = render(GrabItemDialog, { open: true, release, search, initial: suggestions[0], decide: answer(confirmDecision), ongrab: () => {}, focus: 'reasons' });
    await waitFor(() => expect(container.ownerDocument.activeElement?.tagName).toBe('SUMMARY'));
    expect(container.ownerDocument.querySelector('details.reasons')!.hasAttribute('open')).toBe(true);
  });

  it('puts focus on Grab when asked', async () => {
    const { container } = render(GrabItemDialog, { open: true, release, search, initial: suggestions[0], decide: answer(acceptedDecision), ongrab: () => {}, focus: 'grab' });
    await waitFor(() => expect(container.ownerDocument.activeElement).toBe(grabButton(container)));
  });
});
