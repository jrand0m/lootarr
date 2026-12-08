// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import type { ProviderOffer, ProviderOfferInstalled } from '../../api/types';
import { back, choose, created, currentStep, initialValues, installed, next, setValues, skip, soleChoice, start, stepSchema, toggleDefault, wizardSteps } from './providerOnboarding';

const provider: ProviderOfferInstalled = {
  id: 'directplayprofiles', name: 'Direct-play profiles',
  onboarding: { title: 'Set up quality', steps: [{ title: 'Which devices do you watch on?', fields: ['g1Devices', 'g1Receiver'] },
    { title: 'How big should files be?', fields: ['g1Sizes'] }] },
  schema: { fields: [
    { key: 'g1Name', type: 'string', label: 'Name', default: 'My devices' },
    { key: 'g1Devices', type: 'list<enum>', label: 'Devices', default: ['any'], options: [{ value: 'any', label: 'Any device', exclusive: true }] },
    { key: 'g1Sizes', type: 'list<enum>', label: 'Sizes', default: ['medium'], minItems: 1, options: [{ value: 'medium', label: 'Medium' }] },
    { key: 'g1Receiver', type: 'bool', label: 'Receiver', default: false },
    { key: 'token', type: 'secret', label: 'Token', default: 'x' },
  ] },
};
const offer: ProviderOffer = { show: true, showOnEmpty: true, installed: [provider], catalogue: [] };

describe('provider onboarding model', () => {
  it('takes at most five actions on the default path', () => {
    let m = start(offer, true);
    expect(m).toMatchObject({ phase: 'offer', step: 0, actions: 0 });
    const sole = soleChoice(offer)!;
    expect(sole).toEqual({ id: provider.id, installed: true });
    m = choose(m, sole.id, sole.installed, provider);
    expect(m.step).toBe(0);
    expect(m.values).toEqual({ g1Name: 'My devices', g1Devices: ['any'], g1Sizes: ['medium'], g1Receiver: false });
    m = next(m, provider);
    m = next(m, provider);
    expect(m.phase).toBe('preview');
    m = created(m);
    expect(m.phase).toBe('done');
    expect(m.useAsDefault).toBe(true);
    expect(m.actions).toBe(4);
  });

  it('installs from the catalogue first, then starts from the defaults', () => {
    const cat: ProviderOffer = { show: true, showOnEmpty: true, installed: [], catalogue: [{ id: 'directplayprofiles', name: 'Direct-play profiles', version: '1.0.0', permissions: { http: {} } }] };
    const sole = soleChoice(cat)!;
    expect(sole.installed).toBe(false);
    let m = choose(start(cat, true), sole.id, false);
    expect(m.phase).toBe('install');
    m = installed({ ...m, step: 3 }, provider);
    expect(m.phase).toBe('steps');
    expect(m.step).toBe(0);
    expect(m.values.g1Sizes).toEqual(['medium']);
    expect(soleChoice({ ...cat, catalogue: [...cat.catalogue, cat.catalogue[0]] })).toBeUndefined();
  });

  it('shows nothing when there is nothing to offer, and the first-run offer once', () => {
    expect(start(undefined, true).phase).toBe('skipped');
    expect(start({ ...offer, show: false }, true).phase).toBe('skipped');
    expect(start({ ...offer, show: false }, false).phase).toBe('offer');
    expect(skip(start(offer, true)).phase).toBe('skipped');
  });

  it('moves back from the preview and keeps edited values', () => {
    let m = choose({ ...start(offer, true), step: 2 }, provider.id, true, provider);
    expect(m.step).toBe(0);
    m = setValues(m, { g1Devices: ['ps5'] });
    m = next(next(m, provider), provider);
    expect(currentStep(m)).toBe('preview');
    m = back(m, provider);
    expect(currentStep(m)).toBe('s1');
    m = back(back(m, provider), provider);
    expect(m.step).toBe(0);
    expect(m.values.g1Devices).toEqual(['ps5']);
    expect(toggleDefault(m).useAsDefault).toBe(false);
  });

  it('builds each step from its fields', () => {
    expect(stepSchema(provider, 0).fields.map((f) => f.key)).toEqual(['g1Devices', 'g1Receiver']);
    expect(stepSchema(provider, 9).fields).toEqual([]);
    expect(wizardSteps(provider).map((s) => s.id)).toEqual(['s0', 's1', 'preview']);
    expect(wizardSteps(provider)[2].description).toBeUndefined();
    expect(initialValues(provider.schema).token).toBeUndefined();
  });
});
