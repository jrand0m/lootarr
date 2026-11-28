import { describe, it, expect } from 'vitest';
import { fireEvent, render } from '@testing-library/svelte';
import MultiselectField from './MultiselectField.svelte';

const options = [
  { value: 'any', label: 'Any device', exclusive: true },
  { value: 'atv', label: 'Apple TV', group: 'Apple' },
  { value: 'ps5', label: 'PlayStation 5', group: 'Consoles' },
];

describe('MultiselectField', () => {
  it('shows option groups and keeps an exclusive option alone', async () => {
    let got: string[] = [];
    const { getByRole, getByLabelText } = render(MultiselectField, { label: 'Devices', options, value: ['any'], onchange: (v: string[]) => (got = v) });
    expect(getByRole('group', { name: 'Consoles' })).toBeTruthy();
    await fireEvent.click(getByLabelText('PlayStation 5'));
    expect(got).toEqual(['ps5']);
    await fireEvent.click(getByLabelText('Any device'));
    expect(got).toEqual(['any']);
    await fireEvent.click(getByLabelText('Any device'));
    expect(got).toEqual([]);
  });
});
