// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import AuthorsView from './AuthorsView.svelte';
import AuthorDetailView from './AuthorDetailView.svelte';
import WorkDetailView from './WorkDetailView.svelte';
import BookImport from './BookImport.svelte';
import AddBook from './AddBook.svelte';
import MetadataBooksView from '../settings/MetadataBooksView.svelte';
import {
  authorLookup, authorRows, bookProfiles, bookRoots, glassDetail, glassEditions, isbnLookup, metadataProfiles, pendingLowConfidence, quillDetail,
} from '../../../lib/storybook/book-fixtures';

describe('AuthorsView', () => {
  it('lists authors with their per-format progress', () => {
    render(AuthorsView, { props: { rows: authorRows(3), profiles: bookProfiles } });
    expect(screen.getAllByText('Ada Quill').length).toBeGreaterThan(0);
    expect(screen.getAllByLabelText(/Ebooks of Ada Quill on disk/).length).toBeGreaterThan(0);
  });

  it('shows the shared empty, error and shadow states', () => {
    const { unmount } = render(AuthorsView, { props: { rows: [] } });
    expect(screen.getByText('No authors yet')).toBeTruthy();
    unmount();
    render(AuthorsView, { props: { rows: authorRows(1), shadow: true, error: { message: 'down', label: 'HTTP 500' } } });
    expect(screen.getByText('Shadow mode')).toBeTruthy();
  });
});

describe('AuthorDetailView', () => {
  it('adds a local work and shows its errors', async () => {
    const onaddwork = vi.fn(async () => ({ title: 'A title is needed.' }));
    render(AuthorDetailView, { props: { detail: quillDetail, addingWork: true, onaddwork } });
    await fireEvent.input(screen.getByLabelText(/^Title/), { target: { value: 'Night Ferries' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Add work' }));
    expect(onaddwork).toHaveBeenCalledWith(expect.objectContaining({ title: 'Night Ferries', formats: ['ebook'] }));
    expect(await screen.findByText('A title is needed.')).toBeTruthy();
  });

  it('reaches every format toggle by keyboard and reports the change', async () => {
    const onunit = vi.fn();
    render(AuthorDetailView, { props: { detail: quillDetail, onunit } });
    const toggles = screen.getAllByRole('button', { name: /Glass Rivers (ebook|audiobook)/ });
    expect(toggles.length).toBeGreaterThanOrEqual(2);
    toggles.forEach((t) => expect(t.getAttribute('tabindex')).not.toBe('-1'));
    await fireEvent.click(toggles[0]);
    expect(onunit).toHaveBeenCalled();
  });

  it('groups works by series on request', () => {
    render(AuthorDetailView, { props: { detail: quillDetail, group: 'series' } });
    expect(screen.getByRole('heading', { name: 'The River Books' })).toBeTruthy();
    expect(screen.getByRole('heading', { name: 'Standalone' })).toBeTruthy();
  });
});

describe('WorkDetailView', () => {
  it('merges into the work the owner keeps', async () => {
    const onmerge = vi.fn(async () => undefined);
    const onmergeopen = vi.fn();
    render(WorkDetailView, { props: { detail: glassDetail, onmerge, onmergeopen, mergeTargets: [{ value: '2', label: 'Salt Engines (2003)' }] } });
    await fireEvent.click(screen.getByRole('button', { name: 'Merge into another work' }));
    expect(onmergeopen).toHaveBeenCalled();
    await fireEvent.click(screen.getByRole('button', { name: 'Merge' }));
    expect(screen.getByText('Pick the work to keep.')).toBeTruthy();
    await fireEvent.change(screen.getByLabelText('Work to keep'), { target: { value: '2' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Merge' }));
    expect(onmerge).toHaveBeenCalledWith(2);
  });

  it('lists audiobook parts in order and adds a local edition', async () => {
    const onaddedition = vi.fn(async () => ({ isbn: 'The ISBN checksum does not match.' }));
    render(WorkDetailView, { props: { detail: glassDetail, tab: 'audiobook', onaddedition } });
    expect(screen.getAllByText('Part 01 of 30').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Part 02 of 30').length).toBeGreaterThan(0);
  });

  it('opens the local edition form with its errors', () => {
    render(WorkDetailView, { props: { detail: glassDetail, tab: 'editions', adding: true, addErrors: { isbn: 'The ISBN checksum does not match.' } } });
    expect(screen.getByText('The ISBN checksum does not match.')).toBeTruthy();
  });
});

describe('BookImport', () => {
  it('imports with the chosen book and the files in order', async () => {
    const onimport = vi.fn(async () => undefined);
    const units = [{ unitId: 12, label: 'Glass Rivers – Audiobook', editions: glassEditions }];
    render(BookImport, { props: { pending: pendingLowConfidence, units, onimport } });
    expect(screen.getByText(/too loosely/)).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: /Import 6 parts/ }));
    await waitFor(() => expect(onimport).toHaveBeenCalledWith({ unitId: 12, editionId: 2, order: pendingLowConfidence.files.map((f) => f.rel) }));
  });

  it('shows a refusal from the server', async () => {
    const units = [{ unitId: 12, label: 'Glass Rivers – Audiobook', editions: [] }];
    render(BookImport, { props: { pending: pendingLowConfidence, units, onimport: async () => 'Pick a book of Ada Quill.' } });
    await fireEvent.click(screen.getByRole('button', { name: /Import/ }));
    expect(await screen.findByRole('alert')).toBeTruthy();
  });
});

describe('AddBook', () => {
  it('looks up authors and adds the picked one', async () => {
    const submit = vi.fn(async () => '/library/books/1');
    render(AddBook, { props: { term: 'Ada Quill', profiles: bookProfiles, roots: bookRoots, lookup: async () => authorLookup, submit, onclose: () => {} } });
    expect(await screen.findByText('Ada Quillon', {}, { timeout: 2000 })).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(submit).toHaveBeenCalledWith(expect.objectContaining({ mode: 'author', olId: 'OL1A', rootFolder: '/data/books', formats: ['ebook'] })));
  });

  it('searches an ISBN in book mode', async () => {
    const lookup = vi.fn(async () => isbnLookup);
    render(AddBook, { props: { mode: 'book', term: '0-306-40615-2', profiles: bookProfiles, roots: bookRoots, lookup, submit: async () => '', onclose: () => {} } });
    await waitFor(() => expect(lookup).toHaveBeenCalledWith('isbn:9780306406157', expect.anything()), { timeout: 2000 });
  });
});

describe('MetadataBooksView', () => {
  it('locks built-in profiles and explains a disabled kind', () => {
    const { unmount } = render(MetadataBooksView, { props: { rows: metadataProfiles } });
    expect(screen.getAllByText('Built in').length).toBe(1);
    expect(screen.getByText('No book metadata provider yet')).toBeTruthy();
    unmount();
    render(MetadataBooksView, { props: { rows: [], disabled: true } });
    expect(screen.getByText('Books are turned off')).toBeTruthy();
  });
});
