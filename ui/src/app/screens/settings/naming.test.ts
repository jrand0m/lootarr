// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { namingView } from '../../../lib/storybook/integration-fixtures';
import { importFacts, kindTitle, modeText, namingFacts, ruleTone, templateTokens } from './naming';

describe('naming', () => {
  it('describes rename and colon handling with the config lock', () => {
    const tv = namingView.kinds[0];
    expect(namingFacts(tv).map((p) => p.value)).toEqual(['Yes, with the templates below', 'Dash ("A: B" becomes "A- B")']);
    const managed = { key: 'naming.tv.colon', kind: 'file' };
    expect(namingFacts({ ...tv, rename: false, colon: 'odd', colonManagedBy: managed })).toEqual([
      { key: 'rename', label: 'Rename files', value: 'No, files keep their names' },
      { key: 'colon', label: 'Colons in titles', value: 'odd', managed },
    ]);
    expect(kindTitle('movie')).toBe('Movies');
  });

  it('lists the tokens a template uses once each', () => {
    expect(templateTokens('{Series Title} - S{season:00}E{episode:00} - {Series Title}')).toEqual([
      { token: 'Series Title' }, { token: 'season' }, { token: 'episode' },
    ]);
    expect(templateTokens('plain')).toEqual([]);
  });

  it('lists import facts and each recycle rule mode', () => {
    const facts = importFacts(namingView.import);
    expect(facts.map((p) => [p.key, p.value])).toEqual([
      ['placement', 'Hard link, else copy'], ['samples', 'Left out'], ['extras', '.nfo, .srt'], ['recycleDays', '7 days'],
      ['upgradereplace', 'Acts'], ['itemdelete', 'Acts'], ['recyclepurge', 'Logs only'],
    ]);
    const other = importFacts({ ...namingView.import, placement: 'copy', samples: 'kept', extras: [], recycleRules: { recyclepurge: 'off' } });
    expect(other.map((p) => p.value)).toEqual(['copy', 'kept', 'None', '7 days', 'Default', 'Default', 'Off']);
    expect(other.slice(4).every((p) => p.custom === true)).toBe(true);
  });

  it('gives rule modes their words and tones', () => {
    expect(modeText('live')).toBe('Acts');
    expect(modeText('custom')).toBe('custom');
    expect(ruleTone('Acts')).toBe('ok');
    expect(ruleTone('Logs only')).toBe('info');
    expect(ruleTone('Off')).toBe('neutral');
  });
});
