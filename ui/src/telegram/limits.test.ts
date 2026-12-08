// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { dataBytes, limitItems, measure, overLimits } from './limits';
import { fixtures } from './fixtures';
import type { ChatButton, ChatLimits, ChatMessage } from './types';

const limits: ChatLimits = { text: 10, caption: 4, rowButtons: 3, buttons: 5, dataBytes: 6 };
const keys = (n: number, data = 'x'): ChatButton[] => Array.from({ length: n }, (_, i) => ({ label: `${i}`, data }));
const text = (...lines: string[]): ChatMessage => ({ lines: lines.map((t) => [{ text: t }]) });

describe('measure: characters', () => {
  it('counts UTF-16 units of every span plus one per line break', () => {
    const m = measure({ lines: [[{ text: 'ab' }, { text: 'c', style: 'bold' }], [{ text: '🟢' }], []] }, limits);
    expect(m.chars).toBe(3 + 2 + 2);
    expect(m.charLimit).toBe(10);
  });

  it('counts nothing for a message without lines', () => {
    expect(measure({ lines: [] }, limits).chars).toBe(0);
  });

  it('fits exactly at the text limit and breaches one over', () => {
    expect(measure(text('12345', '6789'), limits).breaches).toEqual([]);
    expect(measure(text('12345', '67890'), limits).breaches).toEqual(['chars']);
  });

  it('holds a message with a picture to the caption limit', () => {
    const atLimit = measure({ ...text('1234'), photo: { source: 'p' } }, limits);
    expect(atLimit.charLimit).toBe(4);
    expect(atLimit.caption).toBe(true);
    expect(measure(text('1'), limits).caption).toBe(false);
    expect(atLimit.breaches).toEqual([]);
    expect(measure({ ...text('12345'), photo: {} }, limits).breaches).toEqual(['chars']);
  });
});

describe('measure: buttons', () => {
  it('counts rows, the fullest row, all buttons and the largest data', () => {
    const m = measure({ lines: [], buttons: [keys(2), keys(3, 'abc'), [{ label: 'link', url: 'https://x/' }]] }, limits);
    expect(m).toMatchObject({ rows: 3, maxRow: 3, buttons: 6, maxData: 3 });
  });

  it('measures zero for a message without a keyboard', () => {
    expect(measure(text('x'), limits)).toMatchObject({ rows: 0, maxRow: 0, buttons: 0, maxData: 0, breaches: [] });
  });

  it('fits a row exactly at the limit and breaches one over', () => {
    expect(measure({ lines: [], buttons: [keys(3)] }, limits).breaches).toEqual([]);
    expect(measure({ lines: [], buttons: [keys(4)] }, limits).breaches).toEqual(['rowButtons']);
  });

  it('fits exactly the buttons allowed and breaches one over', () => {
    expect(measure({ lines: [], buttons: [keys(3), keys(2)] }, limits).breaches).toEqual([]);
    expect(measure({ lines: [], buttons: [keys(3), keys(3)] }, limits).breaches).toEqual(['buttons']);
  });

  it('fits data exactly at the byte limit and breaches one over, counted in UTF-8 bytes', () => {
    expect(measure({ lines: [], buttons: [keys(1, 'abcdef')] }, limits).breaches).toEqual([]);
    expect(measure({ lines: [], buttons: [keys(1, 'abcdefg')] }, limits).breaches).toEqual(['dataBytes']);
    expect(dataBytes({ label: 'x', data: 'é🟢' })).toBe(6);
    expect(dataBytes({ label: 'x' })).toBe(0);
  });

  it('lists every limit a message breaches, in order', () => {
    const m = measure({ lines: [[{ text: '12345678901' }]], buttons: [keys(4, 'abcdefg'), keys(2)] }, limits);
    expect(m.breaches).toEqual(['chars', 'rowButtons', 'buttons', 'dataBytes']);
  });
});

describe('limitItems', () => {
  it('shows each limit counted against its maximum', () => {
    const msg: ChatMessage = { lines: [[{ text: '12345' }]], buttons: [keys(2, 'abcd'), keys(1)] };
    expect(limitItems(measure(msg, limits), limits)).toEqual([
      { key: 'chars', label: 'Characters', value: 5, max: 10, text: '5 of 10', over: false },
      { key: 'rowButtons', label: 'Most buttons in a row', value: 2, max: 3, text: '2 of 3 · 2 rows', over: false },
      { key: 'buttons', label: 'Buttons', value: 3, max: 5, text: '3 of 5', over: false },
      { key: 'dataBytes', label: 'Largest button data', value: 4, max: 6, text: '4 of 6 bytes', over: false },
    ]);
  });

  it('counts a caption against the caption limit, one row in the singular, and flags what is over', () => {
    const msg: ChatMessage = { lines: [[{ text: '12345' }]], photo: {}, buttons: [keys(4, 'abcdefg')] };
    const items = limitItems(measure(msg, limits), limits);
    expect(items[0]).toMatchObject({ label: 'Caption characters', max: 4, text: '5 of 4', over: true });
    expect(items[1]).toMatchObject({ text: '4 of 3 · 1 row', over: true });
    expect(items[2].over).toBe(false);
    expect(items[3].over).toBe(true);
  });

  it('counts no rows in the plural', () => {
    expect(limitItems(measure(text('x'), limits), limits)[1].text).toBe('0 of 3 · 0 rows');
  });
});

describe('overLimits', () => {
  it('marks rows past the row limit, keys past the button limit and keys with too much data', () => {
    const rows = [keys(4), [{ label: 'a', data: 'abcdefg' }, { label: 'b', data: 'abcdef' }]];
    expect(overLimits(rows, limits)).toEqual({
      rows: [true, false],
      keys: [[false, false, false, false], [true, true]],
    });
  });

  it('marks no key when the keyboard holds exactly the most buttons allowed', () => {
    expect(overLimits([keys(3), keys(2)], limits).keys.flat()).not.toContain(true);
    expect(overLimits([keys(3), keys(3)], limits).keys.flat().filter(Boolean)).toHaveLength(1);
    expect(overLimits([keys(1, 'abcdef')], limits).keys).toEqual([[false]]); // data of exactly the most bytes allowed
  });

  it('marks nothing on a keyboard within every limit', () => {
    expect(overLimits([keys(3), keys(2)], limits)).toEqual({ rows: [false, false], keys: [[false, false, false], [false, false]] });
  });
});

describe('the golden messages against their limits', () => {
  it('fit when built to fit, and breach when built to breach', () => {
    for (const f of fixtures) {
      const { breaches } = measure(f.message, f.limits);
      expect([f.type, f.sample, f.family, breaches.length > 0]).toEqual([f.type, f.sample, f.family, f.breach]);
    }
  });

  it('include both breach samples, each over a limit', () => {
    const breach = fixtures.filter((f) => f.breach).map((f) => `${f.type}--${f.sample}`);
    expect(new Set(breach)).toEqual(new Set(['status--breach-buttons', 'status--breach-text']));
  });
});
