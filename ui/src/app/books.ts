// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Pure book helpers for the author, work, add and import screens: format names, the item status
// a unit shows, work order and series groups, library summaries, add-form checks, ISBN checks
// and part names. No fetch, no DOM.
import type { BookAuthorRow, BookFormat, BookNewWorks, BookPendingImport, BookUnitStatus, BookUnitView, BookWork, BookSeries } from './api/types';
import type { Option } from './music';

export const formats: BookFormat[] = ['ebook', 'audiobook'];
export const formatLabel: Record<BookFormat, string> = { ebook: 'Ebook', audiobook: 'Audiobook' };

const itemStatus: Record<BookUnitStatus, string> = {
  have: 'cutoff-met', cutoff_unmet: 'cutoff-unmet', unreleased: 'not-available', not_wanted: 'unmonitored', missing: 'missing',
};

/** The shared item status a unit shows. */
export const unitItemStatus = (u: Pick<BookUnitView, 'status'> | undefined): string => (u ? itemStatus[u.status] : 'unmonitored');

/** "Ebook · EPUB", "Audiobook · 30 parts", "Ebook · wanted": what a unit holds, short. */
export function unitSummary(u: BookUnitView): string {
  const what = u.status === 'have' || u.status === 'cutoff_unmet'
    ? [u.quality, u.parts && u.parts > 1 ? `${u.parts} parts` : ''].filter(Boolean).join(', ')
    : u.status === 'unreleased' ? 'not out yet' : u.wanted ? 'wanted' : 'not wanted';
  return `${formatLabel[u.format]} · ${what}`;
}

/** Works by first year, oldest first, undated last, then by title. */
export function workOrder(a: Pick<BookWork, 'firstYear' | 'sortTitle' | 'title'>, b: Pick<BookWork, 'firstYear' | 'sortTitle' | 'title'>): number {
  if (a.firstYear !== b.firstYear) return !a.firstYear ? 1 : !b.firstYear ? -1 : a.firstYear - b.firstYear;
  return (a.sortTitle || a.title).localeCompare(b.sortTitle || b.title);
}

export interface WorkGroup<T> { name: string; works: T[] }

/** Works grouped by series in series order (position, then year); works outside a series come last as "Standalone". */
export function seriesGroups<T extends Pick<BookWork, 'id' | 'firstYear' | 'sortTitle' | 'title' | 'seriesPosition'>>(works: T[], series: BookSeries[]): WorkGroup<T>[] {
  const byId = new Map(works.map((w) => [w.id, w]));
  const used = new Set<number>();
  const pos = (w: T) => Number.parseFloat(w.seriesPosition) || Number.POSITIVE_INFINITY;
  const groups: WorkGroup<T>[] = series.map((s) => {
    const ws = s.workIds.map((id) => byId.get(id)).filter((w): w is T => !!w);
    ws.forEach((w) => used.add(w.id));
    return { name: s.name, works: ws.sort((a, b) => pos(a) - pos(b) || workOrder(a, b)) };
  }).filter((g) => g.works.length);
  const rest = works.filter((w) => !used.has(w.id)).sort(workOrder);
  return rest.length ? [...groups, { name: 'Standalone', works: rest }] : groups;
}

const plural = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`;

/** "2/3 ebooks · 1/1 audiobook": what an author has of what is wanted, per format with any wanted. */
export function authorSummary(r: Pick<BookAuthorRow, 'ebook' | 'audiobook'>): string {
  const parts = formats.filter((f) => r[f].wanted || r[f].have).map((f) => `${r[f].have}/${plural(r[f].wanted, f)}`);
  return parts.join(' · ') || 'Nothing wanted';
}

/** The share of wanted units on disk, 1 when nothing is wanted. */
export const authorRatio = (r: Pick<BookAuthorRow, 'ebook' | 'audiobook'>) => {
  const wanted = r.ebook.wanted + r.audiobook.wanted;
  return wanted ? (r.ebook.have + r.audiobook.have) / wanted : 1;
};

export interface AddForm { formats: BookFormat[]; rootFolder: string; ebookProfile: string; audiobookProfile: string; metadataProfile: string }

/** Field errors of the add form: a format, a root folder and a profile for every chosen format. */
export function addErrors(f: AddForm): Record<string, string> {
  const out: Record<string, string> = {};
  if (!f.formats.length) out.formats = 'Choose ebook, audiobook or both.';
  if (!f.rootFolder.trim()) out.rootFolder = 'Choose a book root folder.';
  if (f.formats.includes('ebook') && !f.ebookProfile) out.ebookProfile = 'Choose an ebook profile.';
  if (f.formats.includes('audiobook') && !f.audiobookProfile) out.audiobookProfile = 'Choose an audiobook profile.';
  if (!f.metadataProfile) out.metadataProfile = 'Choose a metadata profile.';
  return out;
}

/** A valid ISBN-10 or ISBN-13 (spaces and dashes allowed, "isbn:" prefix optional), as 13 digits; "" otherwise. */
export function isbn(term: string): string {
  const d = term.trim().replace(/^isbn:/i, '').replace(/[\s-]/g, '').toUpperCase();
  if (/^\d{13}$/.test(d)) {
    const sum = [...d].reduce((s, c, i) => s + Number(c) * (i % 2 ? 3 : 1), 0);
    return sum % 10 === 0 ? d : '';
  }
  if (!/^\d{9}[\dX]$/.test(d)) return '';
  const sum = [...d].reduce((s, c, i) => s + (c === 'X' ? 10 : Number(c)) * (10 - i), 0);
  if (sum % 11) return '';
  const body = '978' + d.slice(0, 9);
  const check = (10 - ([...body].reduce((s, c, i) => s + Number(c) * (i % 2 ? 3 : 1), 0) % 10)) % 10;
  return body + check;
}

/** "Part 03 of 30"; a single file is "Single file". */
export function partLabel(part: number, parts: number): string {
  if (!part) return 'Single file';
  const w = String(parts).length;
  return `Part ${String(part).padStart(Math.max(2, w), '0')} of ${parts}`;
}

/** Why a book import waits for the owner, in a sentence. */
export function importReason(p: Pick<BookPendingImport, 'reason' | 'work' | 'unit'>): string {
  const book = `${p.work.title} (${p.unit.format})`;
  switch (p.reason) {
    case 'different-book': return `The files carry the ISBN of another book in the library. Pick the right book, or remove the download.`;
    case 'no-files': return `The download holds no ${p.unit.format} files for ${book}.`;
    case 'owner': return `You assigned this download to ${book}; it imports with your choice.`;
  }
  return `The files match ${book} too loosely to import on their own. Check the book and the part order, then import.`;
}

/** Monitoring choices applied once when an author is added. */
export const bookMonitorModes: Option<string>[] = [
  { value: 'all', label: 'All works', description: 'Every work inside the metadata profile, in the formats you pick.' },
  { value: 'future', label: 'Future works', description: 'Only works that are not out yet.' },
  { value: 'latest', label: 'Latest work', description: 'The newest work that is out.' },
  { value: 'none', label: 'Nothing', description: 'Add the author without wanting any work yet.' },
];

/** What happens to works that appear later. */
export const newWorksOptions: Option<BookNewWorks>[] = [
  { value: 'all', label: 'Want every new work', description: 'Works found later are wanted when the metadata profile covers them.' },
  { value: 'new', label: 'Only works released from now on', description: 'Older works found later stay unwanted.' },
  { value: 'none', label: 'Leave new works unwanted', description: 'Nothing found later is searched until you want it.' },
];
