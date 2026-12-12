// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect } from 'vitest';
import { lookupStatus } from './vocabulary';

describe('rule action vocabulary', () => {
  it('names every stored action status in plain words', () => {
    const want: Record<string, string> = {
      planned: 'Planned', acted: 'Done', failed: 'Failed', undone: 'Undone', 'would-act': 'Would act', deferred: 'Deferred', aborted: 'Left alone',
    };
    for (const [value, label] of Object.entries(want)) {
      const s = lookupStatus('actionStatus', value);
      expect(s?.label).toBe(label);
      expect(s?.icon).toBeTruthy();
    }
    expect(lookupStatus('actionStatus', 'failed')?.tone).toBe('error');
    expect(lookupStatus('actionStatus', 'acted')?.tone).toBe('ok');
  });

  it('says where a rule mode comes from', () => {
    expect(lookupStatus('modeSource', 'config')).toMatchObject({ label: 'Managed by config', icon: 'lock', tone: 'managed' });
    expect(lookupStatus('modeSource', 'stored')?.label).toBe('Set here');
    expect(lookupStatus('modeSource', 'stored-all')?.label).toBe('Set by migration');
    expect(lookupStatus('modeSource', 'default')?.label).toBe('Default');
  });

  it('tells a finished run from one that stopped halfway', () => {
    expect(lookupStatus('ruleRun', 'finished')?.label).toBe('Finished');
    expect(lookupStatus('ruleRun', 'running')?.active).toBe(true);
    expect(lookupStatus('ruleRun', 'interrupted')).toMatchObject({ label: 'Interrupted', tone: 'warn' });
  });
});
