// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import {
  bySample, fixtureNamed, fixtures, fixturesOf, fixtureTypes, missingTypes, parseAll, parseFixture, samplesNamed,
} from './fixtures';
import { familyName, kindOf, withoutKind } from './marks';
import type { ChatFixture } from './types';

const limits = { text: 4096, caption: 1024, rowButtons: 8, buttons: 100, dataBytes: 64 };
const good = (over: Record<string, unknown> = {}) => ({
  type: 'item', sample: 'movie', family: 'emoji', title: 'Item · a movie', breach: false, limits,
  message: { lines: [[{ text: '🎬 Dockside (2026)', style: 'bold' }], [{ text: 'IMDb', style: 'link', url: 'https://x/' }]], buttons: [[{ label: 'Go', data: 't:1' }, { label: '↗', url: 'https://x/' }]] },
  ...over,
});
const withMessage = (message: Record<string, unknown>) => good({ message: { lines: [], ...message } });

describe('the golden messages on disk', () => {
  it('all parse into the fixture shape', () => {
    expect(fixtures.length).toBeGreaterThan(0);
    for (const f of fixtures) {
      expect(f.title).not.toBe('');
      expect(['emoji', 'text']).toContain(f.family);
      expect(f.message.lines.length).toBeGreaterThan(0);
    }
  });

  it('come in both families for every sample', () => {
    const names = new Set(fixtures.map((f) => `${f.type}--${f.sample}`));
    for (const n of names) expect(samplesNamed(n).map((f) => f.family)).toEqual(['emoji', 'text']);
  });

  it('are found by type, sample then family, emoji first', () => {
    const status = fixturesOf('status');
    expect(status.every((f) => f.type === 'status')).toBe(true);
    expect(status.slice(0, 2).map((f) => f.family)).toEqual(['emoji', 'text']);
    const samples = status.map((f) => f.sample);
    expect(samples).toEqual([...samples].sort());
  });

  it('keep the order of the types asked for', () => {
    const both = fixturesOf('pick', 'confirm');
    expect(both[0].type).toBe('pick');
    expect(both.at(-1)?.type).toBe('confirm');
  });

  it('name the types on disk and the ones still missing', () => {
    expect(fixtureTypes()).toContain('status');
    expect(new Set(fixtureTypes()).size).toBe(fixtureTypes().length);
    expect(missingTypes(['status', 'no-such-type'])).toEqual(['no-such-type']);
  });

  it('find one sample in one family, and fail on a sample the bot no longer writes', () => {
    expect(fixtureNamed('status--edge-steps').family).toBe('emoji');
    expect(fixtureNamed('status--edge-steps', 'text').family).toBe('text');
    expect(() => fixtureNamed('status--gone')).toThrow('no fixture status--gone--emoji');
  });
});

describe('parseFixture', () => {
  it('accepts a full message and names its picture without the kind mark', () => {
    const f = parseFixture(withMessage({ lines: good().message.lines, photo: { source: 'poster', keep: true } }), 'a.json');
    expect(f.picture).toEqual({ title: 'Dockside (2026)', kind: 'movie' });
  });

  it('leaves the picture out of a text message', () => {
    expect(parseFixture(good(), 'a.json').picture).toBeUndefined();
  });

  it('names a picture after the title when no span is bold, of the movie kind when no mark says', () => {
    const f = parseFixture(withMessage({ lines: [[{ text: 'plain' }]], photo: {} }), 'a.json');
    expect(f.picture).toEqual({ title: 'Item · a movie', kind: 'movie' });
  });

  it('names a picture after the title when the bold span is empty', () => {
    const f = parseFixture(withMessage({ lines: [[{ text: '', style: 'bold' }]], photo: {} }), 'a.json');
    expect(f.picture?.title).toBe('Item · a movie');
  });

  const bad: [string, unknown, string][] = [
    ['not an object', [], 'f.json: expected an object'],
    ['null', null, 'f.json: expected an object'],
    ['a missing type', good({ type: undefined }), 'f.json.type: expected text'],
    ['an unknown family', good({ family: 'art' }), 'f.json.family: expected emoji or text'],
    ['a breach that is not a flag', good({ breach: 'no' }), 'f.json.breach: expected true or false'],
    ['a fractional limit', good({ limits: { ...limits, buttons: 1.5 } }), 'f.json.limits.buttons: expected a whole number'],
    ['lines that are not a list', withMessage({ lines: {} }), 'f.json.message.lines: expected a list'],
    ['an unknown style', withMessage({ lines: [[{ text: 'x', style: 'underline' }]] }), 'f.json.message.lines[0][0].style: expected bold or italic or code or link'],
    ['a span without text', withMessage({ lines: [[{ style: 'bold' }]] }), 'f.json.message.lines[0][0].text: expected text'],
    ['a url that is not text', withMessage({ lines: [[{ text: 'x', url: 1 }]] }), 'f.json.message.lines[0][0].url: expected text'],
    ['a button without a label', withMessage({ buttons: [[{ data: 'x' }]] }), 'f.json.message.buttons[0][0].label: expected text'],
    ['button data that is not text', withMessage({ buttons: [[{ label: 'a', data: 2 }]] }), 'f.json.message.buttons[0][0].data: expected text'],
    ['a photo kept by a word', withMessage({ photo: { keep: 'yes' } }), 'f.json.message.photo.keep: expected true or false'],
  ];
  for (const [name, raw, error] of bad) {
    it(`refuses ${name}`, () => {
      expect(() => parseFixture(raw, 'f.json')).toThrow(error);
    });
  }
});

describe('ordering', () => {
  const f = (type: string, sample: string, family: 'emoji' | 'text') => ({ ...good(), type, sample, family }) as ChatFixture;

  it('puts emoji before character art within a sample, and samples in order', () => {
    expect(bySample(f('s', 'a', 'text'), f('s', 'a', 'emoji'))).toBeGreaterThan(0);
    expect(bySample(f('s', 'a', 'emoji'), f('s', 'a', 'text'))).toBeLessThan(0);
    expect(bySample(f('s', 'b', 'emoji'), f('s', 'a', 'text'))).toBeGreaterThan(0);
  });

  it('orders a whole set by type first', () => {
    const all = parseAll({ '1': f('status', 'a', 'text'), '2': f('help', 'z', 'emoji'), '3': f('status', 'a', 'emoji') });
    expect(all.map((x) => `${x.type}-${x.family}`)).toEqual(['help-emoji', 'status-emoji', 'status-text']);
  });
});

describe('marks', () => {
  it('names the families as the owner picks them', () => {
    expect(familyName('emoji')).toBe('Emoji');
    expect(familyName('text')).toBe('Character art');
    expect(familyName('other' as ChatFixture['family'])).toBe('other');
  });

  it('reads the media kind from the first span opening with a kind mark of the family', () => {
    expect(kindOf([[{ text: 'x' }], [{ text: '📺 ' }, { text: '🎬 b' }]], 'emoji')).toBe('tv');
    expect(kindOf([[{ text: '♪ Album' }]], 'text')).toBe('music');
    expect(kindOf([[{ text: '📚 Book' }]], 'emoji')).toBe('book');
    expect(kindOf([[{ text: '◉ Film' }]], 'text')).toBe('movie');
    expect(kindOf([[{ text: '📦 pack' }]], 'emoji')).toBeUndefined();
    expect(kindOf([[{ text: '🎬 Film' }]], 'text')).toBeUndefined();
  });

  it('drops a leading kind mark and its space only', () => {
    expect(withoutKind('🎬 Dockside', 'emoji')).toBe('Dockside');
    expect(withoutKind('◉ Dockside', 'text')).toBe('Dockside');
    expect(withoutKind('🎬Dockside', 'emoji')).toBe('🎬Dockside');
    expect(withoutKind('Dockside 🎬 ', 'emoji')).toBe('Dockside 🎬 ');
  });
});
