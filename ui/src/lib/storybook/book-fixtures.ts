// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Deterministic book fixtures for the Pages/* book stories: invented authors, works and editions,
// with the same fixed "now" as fixtures.ts (22 Nov 2026, 14:05 UTC). Not a design-system component.
import type {
  BookAuthor, BookAuthorDetail, BookAuthorRow, BookEdition, BookLookup, BookMetadataProfileView, BookPendingImport, BookProfiles,
  BookRename, BookUnitView, BookWork, BookWorkDetail, BookWorkRow, RootFolder,
} from '../../app/api/types';
import { NOW } from './fixtures';

const day = 86_400_000;
const iso = (t: number) => new Date(t).toISOString();

const names = ['Ada Quill', 'Bea Stone', 'Cyrus Vane', 'Dora Lark', 'Eli Marsh', 'Fern Oakley', 'Gil Harrow', 'Hana Reed',
  'Ivo Crane', 'Juno Pike', 'Kit Ferro', 'Lena Moss'];

export const bookAuthor = (i: number, name = names[i % names.length]): BookAuthor => ({
  id: i + 1, olId: `OL${i + 1}A`, name, sortName: name.split(' ').reverse().join(', '), rootFolder: '/data/books', path: `/data/books/${name}`,
  ebookProfile: 'ebook', audiobookProfile: 'audiobook', metadataProfile: 'standard', newWorks: 'all', monitored: i % 6 !== 5, tags: i % 4 === 0 ? ['favourites'] : [],
  addedAt: iso(NOW - (40 - i) * day), refreshedAt: iso(NOW - (i % 5) * day), nextRefresh: iso(NOW + (30 - (i % 5)) * day),
});

/** Rows of the library list; `n` above the 12 names repeats them with a number. */
export function authorRows(n = 12): BookAuthorRow[] {
  return Array.from({ length: n }, (_, i) => {
    const ew = 2 + ((i * 5) % 9);
    const aw = i % 3 === 0 ? 0 : 1 + (i % 4);
    const a = bookAuthor(i, i < names.length ? undefined : `${names[i % names.length]} ${Math.floor(i / names.length) + 1}`);
    return {
      ...a, ebook: { wanted: ew, have: i % 4 === 0 ? ew : Math.max(0, ew - 1 - (i % 3)) }, audiobook: { wanted: aw, have: Math.max(0, aw - (i % 2)) },
      sizeBytes: (ew * 3_000_000) + (aw * 420_000_000), coverUrl: undefined,
    };
  });
}

const unit = (format: 'ebook' | 'audiobook', u: Partial<BookUnitView>): BookUnitView =>
  ({ unitId: format === 'ebook' ? 1 : 2, format, wanted: true, monitored: true, status: 'missing', ...u });

const work = (id: number, title: string, firstYear: number, extra: Partial<BookWork> = {}): BookWork => ({
  id, authorId: 1, olId: `OL${id}W`, local: false, title, sortTitle: title.replace(/^The /, ''), firstYear,
  publishDate: firstYear ? iso(Date.UTC(firstYear, 2, 1)) : null, series: '', seriesPosition: '', collection: false, languages: ['eng'],
  pages: 320, coverId: '', otherAuthors: null, editionsFetchedAt: iso(NOW - 3 * day), ...extra,
});

export const quillWorks: BookWorkRow[] = [
  { ...work(1, 'Glass Rivers', 2001, { series: 'The River Books', seriesPosition: '1' }), units: {
    ebook: unit('ebook', { unitId: 11, status: 'have', quality: 'EPUB', sizeBytes: 2_400_000, parts: 1 }),
    audiobook: unit('audiobook', { unitId: 12, status: 'cutoff_unmet', quality: 'MP3', sizeBytes: 420_000_000, parts: 30 }) } },
  { ...work(2, 'Salt Engines', 2004, { series: 'The River Books', seriesPosition: '2' }), units: {
    ebook: unit('ebook', { unitId: 21 }), audiobook: unit('audiobook', { unitId: 22, wanted: false, monitored: false, status: 'not_wanted' }) } },
  { ...work(3, 'Iron Hills', 2009), units: { ebook: unit('ebook', { unitId: 31, status: 'have', quality: 'AZW3', sizeBytes: 3_100_000, parts: 1 }) } },
  { ...work(4, 'The Quiet Orchard', 2013), units: { ebook: unit('ebook', { unitId: 41, status: 'cutoff_unmet', quality: 'PDF', parts: 1 }) } },
  { ...work(5, 'Lantern Bay', 2027, { publishDate: iso(NOW + 120 * day) }), units: {
    ebook: unit('ebook', { unitId: 51, status: 'unreleased' }), audiobook: unit('audiobook', { unitId: 52, status: 'unreleased' }) } },
];

export const quillDetail: BookAuthorDetail = {
  author: bookAuthor(0), works: quillWorks, series: [{ name: 'The River Books', workIds: [1, 2] }],
};

export const quillEmpty: BookAuthorDetail = { author: { ...bookAuthor(0), refreshedAt: iso(0) }, works: [], series: [] };

export const glassEditions: BookEdition[] = [
  { id: 1, workId: 1, olId: 'OL1M', local: false, isbn13: '9780306406157', format: 'ebook', language: 'eng', publisher: 'Harbour Press', publishDate: iso(Date.UTC(2001, 2, 1)), pages: 320 },
  { id: 2, workId: 1, olId: 'OL2M', local: false, format: 'audiobook', language: 'eng', publisher: 'Tide Audio', durationSec: 36_000, narrator: 'Rae Moss' },
  { id: 3, workId: 1, olId: 'OL3M', local: false, isbn13: '9781861972712', format: '', language: 'fra', publisher: 'Éditions du Quai', pages: 344 },
];

const chapterFiles = Array.from({ length: 30 }, (_, i) => ({
  fileId: 100 + i, path: `/data/books/Ada Quill/Glass Rivers (2001)/Ada Quill - Glass Rivers - ${String(i + 1).padStart(2, '0')}.mp3`,
  size: 14_000_000, quality: 'MP3', part: i + 1,
}));

export const glassDetail: BookWorkDetail = {
  work: quillWorks[0], author: bookAuthor(0), editions: glassEditions, stale: false, units: [
    { ...quillWorks[0].units.ebook!, files: [{ fileId: 9, path: '/data/books/Ada Quill/Glass Rivers (2001)/Ada Quill - Glass Rivers.epub', size: 2_400_000, quality: 'EPUB', part: 0 }] },
    { ...quillWorks[0].units.audiobook!, files: chapterFiles },
  ],
};

export const saltDetail: BookWorkDetail = {
  work: quillWorks[1], author: bookAuthor(0), editions: [], stale: false,
  units: [quillWorks[1].units.ebook!, quillWorks[1].units.audiobook!],
};

export const bookProfiles: BookProfiles = {
  ebook: [{ key: 'ebook', name: 'Ebook', cutoff: 'ebook-epub', isDefault: true }],
  audiobook: [{ key: 'audiobook', name: 'Audiobook', cutoff: 'audiobook-m4b', isDefault: true }],
  metadata: [
    { key: 'standard', name: 'Standard', minPages: 0, languages: null, excludeCollections: true, builtin: true },
    { key: 'english', name: 'English only', minPages: 40, languages: ['eng'], excludeCollections: true, builtin: false },
  ],
  defaults: { ebook: 'ebook', audiobook: 'audiobook', metadata: 'standard' },
};

export const metadataProfiles: BookMetadataProfileView[] = bookProfiles.metadata.map((p, i) => ({ ...p, inUse: i ? 3 : 9 }));

export const bookRoots: RootFolder[] = [
  { path: '/data/books', kind: 'book', accessible: true, freeSpace: 812_000_000_000 },
];

export const authorLookup: BookLookup = {
  authors: [
    { id: 'OL1A', name: 'Ada Quill', birthYear: 1968, workCount: 14, topWork: 'Glass Rivers', libraryId: 0 },
    { id: 'OL7A', name: 'Ada Quillon', birthYear: 1902, deathYear: 1977, workCount: 3, topWork: 'Paper Wolves', libraryId: 0 },
    { id: 'OL2A', name: 'Bea Stone', workCount: 6, topWork: 'Harbour Lights', libraryId: 2 },
  ],
  works: [],
};

export const isbnLookup: BookLookup = {
  authors: [],
  works: [{ id: 'OL1W', title: 'Glass Rivers', authorIds: ['OL1A'], authorNames: ['Ada Quill'], firstYear: 2001, series: 'The River Books',
    libraryId: 0, authorName: 'Ada Quill', edition: { id: 'OL1M', workId: 'OL1W', title: 'Glass Rivers', isbn13: ['9780306406157'], format: 'ebook', publishers: ['Harbour Press'] } }],
};

export const ownedLookup: BookLookup = {
  authors: [],
  works: [{ ...isbnLookup.works[0], libraryId: 1 }],
};

export const pendingLowConfidence: BookPendingImport = {
  downloadId: 7, unit: { id: 12, workId: 1, format: 'audiobook' }, work: quillWorks[0], author: bookAuthor(0), reason: 'low-confidence',
  candidates: [{ editionId: 2, score: 0.3, evidence: 'names' }],
  files: Array.from({ length: 6 }, (_, i) => ({ rel: `Glass.Rivers.Unabridged/Track ${[1, 2, 3, 10, 11, 12][i]}.mp3`, size: 14_000_000, part: i + 1 })),
};

export const pendingDifferent: BookPendingImport = {
  ...pendingLowConfidence, downloadId: 8, unit: { id: 21, workId: 2, format: 'ebook' }, work: quillWorks[1], reason: 'different-book',
  candidates: [{ editionId: 1, score: 0.2, evidence: 'isbn' }], files: [{ rel: 'salt-engines.epub', size: 2_000_000, part: 0 }],
};

export const pendingNoCandidates: BookPendingImport = { ...pendingLowConfidence, downloadId: 9, candidates: [], files: [{ rel: 'upload/book.m4b', size: 380_000_000, part: 0 }] };

export const renames: BookRename[] = [
  { fileId: 9, from: '/data/books/Ada Quill/old/glass.epub', to: '/data/books/Ada Quill/Glass Rivers (2001)/Ada Quill - Glass Rivers.epub' },
  { fileId: 31, from: '/data/books/Ada Quill/iron hills.azw3', to: '/data/books/Ada Quill/Iron Hills (2009)/Ada Quill - Iron Hills.azw3' },
];
