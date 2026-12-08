// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// A bot message measured against the chat platform's limits, counted as the bot counts:
// characters in UTF-16 units (an emoji outside the basic plane counts two) with one per line
// break, button data in UTF-8 bytes.
import { formatCount } from '../lib/format/quantity';
import type { ChatButton, ChatLimits, ChatMessage, ChatSpan } from './types';

/** A limit a message can go over. */
export type Breach = 'chars' | 'rowButtons' | 'buttons' | 'dataBytes';

export interface Measured {
  chars: number;
  /** The message has a picture: its lines are a caption. */
  caption: boolean;
  /** The caption limit for a message with a picture, else the text limit. */
  charLimit: number;
  rows: number;
  /** Buttons in the fullest row. */
  maxRow: number;
  buttons: number;
  /** Bytes of the largest button data. */
  maxData: number;
  breaches: Breach[];
}

const encoder = new TextEncoder();

/** Bytes of a button's data. */
export function dataBytes(button: ChatButton): number {
  return encoder.encode(button.data ?? '').length;
}

function charCount(lines: ChatSpan[][]): number {
  const spans = lines.flat().reduce((n, s) => n + s.text.length, 0);
  return spans + Math.max(lines.length - 1, 0);
}

const largest = (values: number[]) => values.reduce((a, b) => Math.max(a, b), 0);

export function measure(message: ChatMessage, limits: ChatLimits): Measured {
  const rows = message.buttons ?? [];
  const keys = rows.flat();
  const m = {
    chars: charCount(message.lines),
    caption: !!message.photo,
    charLimit: message.photo ? limits.caption : limits.text,
    rows: rows.length,
    maxRow: largest(rows.map((r) => r.length)),
    buttons: keys.length,
    maxData: largest(keys.map(dataBytes)),
  };
  const over: [Breach, boolean][] = [
    ['chars', m.chars > m.charLimit],
    ['rowButtons', m.maxRow > limits.rowButtons],
    ['buttons', m.buttons > limits.buttons],
    ['dataBytes', m.maxData > limits.dataBytes],
  ];
  return { ...m, breaches: over.filter(([, o]) => o).map(([b]) => b) };
}

/** Which rows hold too many buttons, and which keys come past the button limit or carry too much data. */
export function overLimits(rows: ChatButton[][], limits: ChatLimits): { rows: boolean[]; keys: boolean[][] } {
  let seen = 0;
  const keys = rows.map((row) => row.map((b) => ++seen > limits.buttons || dataBytes(b) > limits.dataBytes));
  return { rows: rows.map((r) => r.length > limits.rowButtons), keys };
}

/** One limit as the preview shows it: what is counted, how much of the maximum, and whether it is over. */
export interface LimitItem {
  key: Breach;
  label: string;
  value: number;
  max: number;
  text: string;
  over: boolean;
}

const plural = (n: number, one: string) => `${formatCount(n)} ${one}${n === 1 ? '' : 's'}`;

export function limitItems(m: Measured, limits: ChatLimits): LimitItem[] {
  const item = (key: Breach, label: string, value: number, max: number, text = formatCount(value, max)): LimitItem =>
    ({ key, label, value, max, text, over: m.breaches.includes(key) });
  return [
    item('chars', m.caption ? 'Caption characters' : 'Characters', m.chars, m.charLimit),
    item('rowButtons', 'Most buttons in a row', m.maxRow, limits.rowButtons, `${formatCount(m.maxRow, limits.rowButtons)} · ${plural(m.rows, 'row')}`),
    item('buttons', 'Buttons', m.buttons, limits.buttons),
    item('dataBytes', 'Largest button data', m.maxData, limits.dataBytes, `${formatCount(m.maxData, limits.dataBytes)} bytes`),
  ];
}
