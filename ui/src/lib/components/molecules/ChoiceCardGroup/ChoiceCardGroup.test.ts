// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect } from 'vitest';
import { fireEvent, render } from '@testing-library/svelte';
import ChoiceCardGroup from './ChoiceCardGroup.svelte';
import { groupChoices, toggleChoice } from './choices';

const devices = [
  { value: 'any', label: 'Any device', exclusive: true },
  { value: 'atv', label: 'Apple TV', group: 'Apple' },
  { value: 'ps5', label: 'PlayStation 5', group: 'Consoles' },
  { value: 'xbox', label: 'Xbox', group: 'Consoles' },
];

describe('toggleChoice', () => {
  it('clears the exclusive option when another is chosen, and the others when it is', () => {
    expect(toggleChoice(['any'], devices, 'ps5', true)).toEqual(['ps5']);
    expect(toggleChoice(['ps5', 'atv'], devices, 'any', true)).toEqual(['any']);
  });
  it('keeps min and max', () => {
    expect(toggleChoice(['ps5'], devices, 'ps5', false, 1)).toEqual(['ps5']);
    expect(toggleChoice(['ps5', 'atv'], devices, 'ps5', false, 1)).toEqual(['atv']);
    expect(toggleChoice(['ps5', 'atv'], devices, 'xbox', true, 0, 2)).toEqual(['ps5', 'atv']);
    expect(toggleChoice(['ps5'], devices, 'ghost', true)).toEqual(['ps5']);
    expect(toggleChoice(['ps5'], devices, 'xbox', true, 0, 1)).toEqual(['ps5']);
    expect(toggleChoice(['ps5'], devices, 'xbox', true, 0, 2)).toEqual(['ps5', 'xbox']);
  });
  it('groups in first-appearance order', () => {
    expect(groupChoices(devices).map((g) => [g.group, g.options.length])).toEqual([['', 1], ['Apple', 1], ['Consoles', 2]]);
  });
});

describe('ChoiceCardGroup', () => {
  it('names each group and card for assistive technology', () => {
    const { getByRole, getAllByRole, getByLabelText } = render(ChoiceCardGroup, { label: 'Devices', options: devices, value: ['any'] });
    expect(getByRole('group', { name: 'Consoles' })).toBeTruthy();
    expect(getAllByRole('checkbox')).toHaveLength(4);
    expect((getByLabelText('Any device') as HTMLInputElement).checked).toBe(true);
  });

  it('applies the exclusive rule and reports the value', async () => {
    let got: string[] = [];
    const { getByLabelText } = render(ChoiceCardGroup, { label: 'Devices', options: devices, value: ['any'], min: 1, onchange: (v: string[]) => (got = v) });
    await fireEvent.click(getByLabelText('PlayStation 5'));
    expect(got).toEqual(['ps5']);
    expect((getByLabelText('Any device') as HTMLInputElement).checked).toBe(false);
    await fireEvent.click(getByLabelText('PlayStation 5'));
    expect((getByLabelText('PlayStation 5') as HTMLInputElement).checked).toBe(true); // min 1
  });

  it('moves focus between cards with the arrow keys', async () => {
    const { getByLabelText } = render(ChoiceCardGroup, { label: 'Devices', options: devices, value: [] });
    const first = getByLabelText('Any device') as HTMLInputElement;
    first.focus();
    await fireEvent.keyDown(first, { key: 'ArrowDown' });
    expect(document.activeElement).toBe(getByLabelText('Apple TV'));
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowUp' });
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowUp' });
    expect(document.activeElement).toBe(getByLabelText('Xbox'));
  });

  it('disables the rest once max is reached', () => {
    const { getByLabelText } = render(ChoiceCardGroup, { label: 'Devices', options: devices, value: ['ps5', 'atv'], max: 2 });
    expect((getByLabelText('Xbox') as HTMLInputElement).disabled).toBe(true);
    expect((getByLabelText('PlayStation 5') as HTMLInputElement).disabled).toBe(false);
  });
});
