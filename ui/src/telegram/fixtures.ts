// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// The bot's golden messages (one JSON file per type, sample and family), read once and checked
// where they enter. A new file shows up in every story of its type with no story edit.
import { kindOf, withoutKind } from './marks';
import type { ChatFamily, ChatFixture } from './types';

type Check = (value: unknown, at: string) => void;

function fail(at: string, want: string): never {
  throw new Error(`${at}: expected ${want}`);
}

const text: Check = (v, at) => {
  if (typeof v !== 'string') fail(at, 'text');
};
const count: Check = (v, at) => {
  if (!Number.isInteger(v)) fail(at, 'a whole number');
};
const flag: Check = (v, at) => {
  if (typeof v !== 'boolean') fail(at, 'true or false');
};
const oneOf =
  (...allowed: string[]): Check =>
  (v, at) => {
    if (!allowed.includes(v as string)) fail(at, allowed.join(' or '));
  };
const optional =
  (check: Check): Check =>
  (v, at) => {
    if (v !== undefined) check(v, at);
  };
const list =
  (check: Check): Check =>
  (v, at) => {
    if (!Array.isArray(v)) fail(at, 'a list');
    v.forEach((item, i) => check(item, `${at}[${i}]`));
  };
const shape =
  (fields: Record<string, Check>): Check =>
  (v, at) => {
    if (typeof v !== 'object' || v === null || Array.isArray(v)) fail(at, 'an object');
    for (const [key, check] of Object.entries(fields)) check((v as Record<string, unknown>)[key], `${at}.${key}`);
  };

const span = shape({ text, style: optional(oneOf('bold', 'italic', 'code', 'link')), url: optional(text) });
const button = shape({ label: text, data: optional(text), url: optional(text) });
const fixtureShape = shape({
  type: text,
  sample: text,
  family: oneOf('emoji', 'text'),
  title: text,
  breach: flag,
  limits: shape({ text: count, caption: count, rowButtons: count, buttons: count, dataBytes: count }),
  message: shape({
    lines: list(list(span)),
    buttons: optional(list(list(button))),
    photo: optional(shape({ source: optional(text), keep: optional(flag) })),
  }),
});

/** Checks one fixture file and names the picture of a message that has one. */
export function parseFixture(raw: unknown, file: string): ChatFixture {
  fixtureShape(raw, file);
  const fixture = raw as ChatFixture;
  return fixture.message.photo ? { ...fixture, picture: pictureOf(fixture) } : fixture;
}

// The picture's name is the first bold span without its kind mark; the kind comes from the marks.
function pictureOf({ message, family, title }: ChatFixture): NonNullable<ChatFixture['picture']> {
  const name = message.lines.flat().find((s) => s.style === 'bold')?.text || title;
  return { title: withoutKind(name, family), kind: kindOf(message.lines, family) ?? 'movie' };
}

const families: ChatFamily[] = ['emoji', 'text'];

/** Orders fixtures by sample, then emoji before character art. */
export function bySample(a: ChatFixture, b: ChatFixture): number {
  return a.sample.localeCompare(b.sample) || families.indexOf(a.family) - families.indexOf(b.family);
}

/** Parses every file of a glob result, ordered by type, then sample, then family. */
export function parseAll(files: Record<string, unknown>): ChatFixture[] {
  const all = Object.entries(files).map(([file, raw]) => parseFixture(raw, file));
  return all.sort((a, b) => a.type.localeCompare(b.type) || bySample(a, b));
}

export const fixtures = parseAll(import.meta.glob('@chatfixtures/*.json', { eager: true, import: 'default' }));

/** Every fixture of the types, type by type in the order given. */
export function fixturesOf(...types: string[]): ChatFixture[] {
  return types.flatMap((t) => fixtures.filter((f) => f.type === t));
}

/** The types with no fixture yet. */
export function missingTypes(types: readonly string[]): string[] {
  return types.filter((t) => !fixtures.some((f) => f.type === t));
}

/** Every family of the named samples (`status--edge-steps`), in the order given. */
export function samplesNamed(...names: string[]): ChatFixture[] {
  return names.flatMap((n) => fixtures.filter((f) => `${f.type}--${f.sample}` === n));
}

/** The one fixture of a sample in a family; fails loudly when the bot stopped writing it. */
export function fixtureNamed(name: string, family: ChatFamily = 'emoji'): ChatFixture {
  const found = samplesNamed(name).find((f) => f.family === family);
  if (!found) throw new Error(`no fixture ${name}--${family}`);
  return found;
}

/** Every type on disk. */
export function fixtureTypes(): string[] {
  return [...new Set(fixtures.map((f) => f.type))];
}
