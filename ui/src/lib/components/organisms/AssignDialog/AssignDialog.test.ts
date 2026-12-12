// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent, waitFor } from '@testing-library/svelte';
import AssignDialog from './AssignDialog.svelte';
import { ambiguousOptions, movieOptions, noMatchOptions, tvOptions, harbourLights } from '../../../storybook/assign-fixtures';
import type { AssignResult } from '../../../assign/model';

const ok = (id: number): AssignResult => ({ id, status: 'assigned', links: [], message: 'Filed' });
const assignBtn = (q: { getByRole: (role: 'button', o: { name: string }) => HTMLElement }) => q.getByRole('button', { name: 'Assign' }) as HTMLButtonElement;

describe('AssignDialog', () => {
  it('starts from the series the name names, with its covered episodes, and assigns them', async () => {
    const onsubmit = vi.fn().mockResolvedValue(ok(41));
    const q = render(AssignDialog, { open: true, modal: false, options: tvOptions, onsubmit });
    expect(q.getByText('Not linked to a library item: lootarr cannot import it')).toBeTruthy();
    expect(q.getByText('Harbour Lights · S02')).toBeTruthy();
    expect(q.container.textContent).toContain('Files it under “tv” in qbit (now “tv-sonarr”).');
    expect((q.getByRole('radio', { name: 'Harbour Lights' }) as HTMLInputElement).checked).toBe(true);
    await fireEvent.click(assignBtn(q));
    expect(onsubmit).toHaveBeenCalledWith({ kind: 'tv', confirm: false, target: { id: 41, items: harbourLights.links } });
    expect(q.queryByText('Not assigned')).toBeNull();
  });

  it('waits for a pick when several items match, then asks to confirm what the name does not name', async () => {
    const onsubmit = vi.fn()
      .mockResolvedValueOnce({ id: 43, status: 'needs-confirmation', links: [], message: 'The release name does not name everything you picked' })
      .mockResolvedValueOnce(ok(43));
    const q = render(AssignDialog, { open: true, modal: false, options: ambiguousOptions, onsubmit });
    expect(assignBtn(q).disabled).toBe(true);
    await fireEvent.click(q.getByRole('radio', { name: 'Dockside', description: '1987' }));
    expect(assignBtn(q).disabled).toBe(false);
    await fireEvent.click(assignBtn(q));
    await waitFor(() => expect(q.getByText('Needs your choice')).toBeTruthy());
    expect(assignBtn(q).disabled).toBe(true);
    await fireEvent.click(q.getByRole('checkbox', { name: 'Link anyway' }));
    await fireEvent.click(assignBtn(q));
    expect(onsubmit).toHaveBeenLastCalledWith({ kind: 'movie', confirm: true, target: { id: 43, items: [{ kind: 'movie', id: 2 }] } });
  });

  it('leaves a download nothing matches unlinked', async () => {
    const onsubmit = vi.fn().mockResolvedValue(ok(44));
    const q = render(AssignDialog, { open: true, modal: false, options: noMatchOptions, onsubmit });
    expect(q.getByText('Nothing in the library matches the name. Search for it, or leave it unlinked.')).toBeTruthy();
    await fireEvent.click(assignBtn(q));
    expect(onsubmit).toHaveBeenCalledWith({ kind: 'movie', confirm: false, target: { id: 44, unlinked: true } });
  });

  it('requires a library item when unlinked is not allowed, and starts over for another download', async () => {
    const onsubmit = vi.fn().mockResolvedValue(ok(0));
    const q = render(AssignDialog, { open: true, modal: false, options: { ...noMatchOptions, download: 0 }, onsubmit, allowUnlinked: false });
    expect(q.getByText('Nothing in the library matches the name. Search for it.')).toBeTruthy();
    expect(q.queryByRole('radio', { name: 'Leave it unlinked' })).toBeNull();
    expect(assignBtn(q).disabled).toBe(true);
    await q.rerender({ options: { ...movieOptions, download: 0 } });
    expect(assignBtn(q).disabled).toBe(false);
    await fireEvent.click(assignBtn(q));
    expect(onsubmit).toHaveBeenCalledWith(expect.objectContaining({ target: expect.objectContaining({ id: 0, items: expect.any(Array) }) }));
  });

  it('shows failures inline, thrown or answered', async () => {
    const onsubmit = vi.fn().mockRejectedValueOnce(new Error('network down')).mockResolvedValueOnce({ id: 42, status: 'failed', links: [], message: 'category: not supported' });
    const q = render(AssignDialog, { open: true, modal: false, options: movieOptions, onsubmit });
    await fireEvent.click(assignBtn(q));
    await waitFor(() => expect(q.getByText('network down')).toBeTruthy());
    await fireEvent.click(assignBtn(q));
    await waitFor(() => expect(q.getByText('category: not supported')).toBeTruthy());
    await fireEvent.click(q.getByRole('radio', { name: 'Leave it unlinked' }));
    expect(q.queryByText('Not assigned')).toBeNull();
  });

  it('changes kind and searches the library', async () => {
    vi.useFakeTimers();
    const onkind = vi.fn(), onsearch = vi.fn();
    const q = render(AssignDialog, { open: true, modal: false, options: movieOptions, onkind, onsearch });
    await fireEvent.click(q.getByRole('radio', { name: 'TV' }));
    expect(onkind).toHaveBeenCalledWith('tv');
    expect((q.getByRole('radio', { name: 'Books' }) as HTMLInputElement).disabled).toBe(true);
    const box = q.getByRole('searchbox', { name: 'Search the library' });
    await fireEvent.input(box, { target: { value: 'dock ' } });
    await fireEvent.input(box, { target: { value: 'docks ' } });
    vi.advanceTimersByTime(300);
    expect(onsearch).toHaveBeenCalledOnce();
    expect(onsearch).toHaveBeenCalledWith('docks');
    vi.useRealTimers();
  });

  it('keeps the picked item listed while a search shows others', async () => {
    const q = render(AssignDialog, { open: true, modal: false, options: movieOptions });
    await q.rerender({ open: true, modal: false, options: { ...movieOptions, candidates: [movieOptions.candidates[1]] } });
    expect((q.getByRole('radio', { name: 'Dockside', description: '2026' }) as HTMLInputElement).checked).toBe(true);
    expect(q.getByRole('radio', { name: 'Dockside', description: '1987' })).toBeTruthy();
    await q.rerender({ open: true, modal: false, options: { ...movieOptions, candidates: [] }, searching: false });
    expect(q.getAllByRole('radio', { name: 'Dockside' })).toHaveLength(1);
  });

  it('says why a kind cannot be used and what shadow mode does', async () => {
    const book = render(AssignDialog, { open: true, modal: false, options: { ...noMatchOptions, kind: 'book' } });
    expect(book.getByText('Books cannot be imported yet')).toBeTruthy();
    expect(assignBtn(book).disabled).toBe(true);
    book.unmount();
    const music = render(AssignDialog, { open: true, modal: false, options: { ...noMatchOptions, kind: 'music' } });
    expect(music.getByText(/Music is in shadow mode/)).toBeTruthy();
    music.unmount();
    const tv = render(AssignDialog, { open: true, modal: false, options: tvOptions });
    await fireEvent.click(tv.getByRole('checkbox', { name: 'Season 2' }));
    expect(tv.getByText('Pick at least one episode.')).toBeTruthy();
    expect(assignBtn(tv).disabled).toBe(true);
  });

  it('shows the load and its error', () => {
    const loading = render(AssignDialog, { open: true, modal: false });
    expect(loading.container.querySelector('[aria-busy="true"]')).toBeTruthy();
    loading.unmount();
    const failed = render(AssignDialog, { open: true, modal: false, loadError: 'gone' });
    expect(failed.getByText("Couldn't load the choices")).toBeTruthy();
  });

  it('cancels', async () => {
    const onclose = vi.fn();
    const q = render(AssignDialog, { open: true, options: movieOptions, onclose });
    await fireEvent.click(q.getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(onclose).toHaveBeenCalled());
  });
});
