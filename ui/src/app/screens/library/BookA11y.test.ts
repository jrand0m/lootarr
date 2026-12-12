// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { afterEach, describe, expect, it } from 'vitest';
import { cleanup, render } from '@testing-library/svelte';
import axe from 'axe-core';
import AuthorsView from './AuthorsView.svelte';
import AuthorDetailView from './AuthorDetailView.svelte';
import WorkDetailView from './WorkDetailView.svelte';
import BookImport from './BookImport.svelte';
import AddBook from './AddBook.svelte';
import MetadataBooksView from '../settings/MetadataBooksView.svelte';
import {
  authorLookup, authorRows, bookProfiles, bookRoots, glassDetail, glassEditions, metadataProfiles, pendingLowConfidence, quillDetail,
} from '../../../lib/storybook/book-fixtures';

// Colour contrast needs a real layout engine; the Storybook addon checks it.
const rules = { 'color-contrast': { enabled: false } };

// main is where the app shell shows a screen.
function main(): { target: HTMLElement } {
  const el = document.createElement('main');
  document.body.appendChild(el);
  return { target: el };
}

async function violations(): Promise<string[]> {
  const res = await axe.run(document.body, { rules });
  return res.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`);
}

const noop = () => {};
const views: [string, () => void][] = [
  ['authors', () => render(AuthorsView, { ...main(), props: { rows: authorRows(3), profiles: bookProfiles, shadow: true } })],
  ['author', () => render(AuthorDetailView, { ...main(), props: { detail: quillDetail } })],
  ['author, local work form', () => render(AuthorDetailView, { ...main(), props: { detail: quillDetail, addingWork: true, workErrors: { title: 'A title is needed.' } } })],
  ['work, merge form', () => render(WorkDetailView, { ...main(), props: { detail: glassDetail, merging: true, onmerge: async () => undefined, mergeTargets: [{ value: '2', label: 'Salt Engines' }] } })],
  ['work, audiobook parts', () => render(WorkDetailView, { ...main(), props: { detail: glassDetail, tab: 'audiobook' } })],
  ['work, local edition form', () => render(WorkDetailView, { ...main(), props: { detail: glassDetail, tab: 'editions', adding: true, addErrors: { isbn: 'The ISBN checksum does not match.' } } })],
  ['manual import', () => render(BookImport, { ...main(), props: { pending: pendingLowConfidence, units: [{ unitId: 12, label: 'Glass Rivers – Audiobook', editions: glassEditions }], onimport: async () => '' } })],
  ['add', () => render(AddBook, { ...main(), props: { term: 'Ada Quill', profiles: bookProfiles, roots: bookRoots, lookup: async () => authorLookup, submit: async () => '', onclose: noop } })],
  ['book metadata', () => render(MetadataBooksView, { ...main(), props: { rows: metadataProfiles } })],
];

describe('book screens are accessible', () => {
  afterEach(() => {
    cleanup();
    document.body.replaceChildren();
  });
  it.each(views)('%s has no axe violations', async (_, show) => {
    show();
    expect(await violations()).toEqual([]);
  });
});

describe('a large book library', () => {
  afterEach(cleanup);

  it('lists 500 authors in under a second', () => {
    const rows = authorRows(500);
    const start = performance.now();
    render(AuthorsView, { ...main(), props: { rows, profiles: bookProfiles } });
    const ms = performance.now() - start;
    expect(ms).toBeLessThan(1000);
  });
});
