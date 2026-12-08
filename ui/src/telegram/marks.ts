// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// The chat bot's vocabulary: one meaning, its emoji and its character art. The bot checks
// the file when it loads, so it is read here as it is.
import vocabulary from '@chatmarks';
import type { MediaKind } from '../lib/tokens';
import type { ChatFamily, ChatSpan } from './types';

export interface Mark {
  key: string;
  group: string;
  /** The legend word of a status. */
  word?: string;
  emoji: string;
  text: string;
  description: string;
  usedIn: string[];
}

/** A glyph both families share. */
export interface NeutralMark {
  key: string;
  glyph: string;
  description: string;
  usedIn: string[];
}

export interface Vocabulary {
  version: number;
  families: { key: ChatFamily; name: string }[];
  marks: Mark[];
  neutral: NeutralMark[];
}

export const marks: Vocabulary = vocabulary;

/** The family's name as the owner picks it: "Emoji" or "Character art". */
export function familyName(family: ChatFamily): string {
  return marks.families.find((f) => f.key === family)?.name ?? family;
}

const pictureKinds: Record<string, MediaKind> = { 'kind.movie': 'movie', 'kind.series': 'tv', 'kind.music': 'music', 'kind.book': 'book' };

/** The media kind of a message: its first span that opens with a kind mark of the family. */
export function kindOf(lines: ChatSpan[][], family: ChatFamily): MediaKind | undefined {
  const kinds = marks.marks.filter((m) => m.key in pictureKinds);
  for (const span of lines.flat()) {
    const mark = kinds.find((m) => span.text.startsWith(m[family]));
    if (mark) return pictureKinds[mark.key];
  }
  return undefined;
}

/** A text without the kind mark it opens with. */
export function withoutKind(text: string, family: ChatFamily): string {
  const mark = marks.marks.find((m) => m.group === 'kind' && text.startsWith(`${m[family]} `));
  return mark ? text.slice(mark[family].length + 1) : text;
}
