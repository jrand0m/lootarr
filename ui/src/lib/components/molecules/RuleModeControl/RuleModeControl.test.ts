// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent } from '@testing-library/svelte';
import RuleModeControl from './RuleModeControl.svelte';

const radios = (c: HTMLElement) => [...c.querySelectorAll<HTMLButtonElement>('[role="radio"]')];

describe('RuleModeControl', () => {
  it('switches the mode and says it is the default', async () => {
    const onchange = vi.fn();
    const { container, getByText } = render(RuleModeControl, { ruleId: 'deadrelease', mode: 'dry-run', source: 'default', onchange });
    expect(radios(container).map((r) => r.textContent!.trim())).toEqual(['Off', 'Dry run', 'Live']);
    expect(getByText('Default')).toBeTruthy();
    await fireEvent.click(radios(container)[2]);
    expect(onchange).toHaveBeenCalledWith('live');
  });

  it('shows the mode it is given until that changes, so a declined change leaves it as it was', async () => {
    const onchange = vi.fn();
    const { container, rerender } = render(RuleModeControl, { ruleId: 'r', mode: 'dry-run', source: 'default', onchange });
    await fireEvent.click(radios(container)[2]);
    expect(radios(container).map((r) => r.getAttribute('aria-checked'))).toEqual(['false', 'true', 'false']);
    await fireEvent.click(radios(container)[2]);
    expect(onchange).toHaveBeenCalledTimes(2);
    await rerender({ ruleId: 'r', mode: 'live', source: 'stored', onchange });
    expect(radios(container).map((r) => r.getAttribute('aria-checked'))).toEqual(['false', 'false', 'true']);
  });

  it('moves with the arrow keys', async () => {
    const onchange = vi.fn();
    const { container } = render(RuleModeControl, { ruleId: 'r', mode: 'off', source: 'default', onchange });
    await fireEvent.keyDown(container.querySelector('[role="radiogroup"]')!, { key: 'ArrowRight' });
    expect(onchange).toHaveBeenCalledWith('dry-run');
  });

  it('offers to go back to the default when set here', async () => {
    const onreset = vi.fn();
    const { getByText, getByRole } = render(RuleModeControl, { ruleId: 'r', mode: 'live', source: 'stored', stored: { mode: 'live', used: true }, onreset });
    expect(getByText('Set here')).toBeTruthy();
    await fireEvent.click(getByRole('button', { name: 'Back to default' }));
    expect(onreset).toHaveBeenCalled();
  });

  it('is locked when the config sets the mode', () => {
    const { container, queryByRole } = render(RuleModeControl, {
      ruleId: 'deadrelease', mode: 'live', source: 'config', managed: { key: 'automation.rules.deadrelease.mode', kind: 'file', file: '/c/lootarr.yml' },
    });
    expect(radios(container).every((r) => r.disabled)).toBe(true);
    expect(container.querySelector('[title]')!.getAttribute('title')).toBe('Managed by automation.rules.deadrelease.mode via config file /c/lootarr.yml');
    expect(queryByRole('button', { name: 'Back to default' })).toBeNull();
  });

  it('says a stored mode the config overrides is not used', () => {
    const { container } = render(RuleModeControl, {
      ruleId: 'r', mode: 'live', source: 'config', managed: { key: 'automation.rules.r.mode', kind: 'env' }, stored: { mode: 'off', used: false },
    });
    expect(container.textContent).toContain('Stored mode Off is not used: the config wins');
  });

  it('names a migration as the source', () => {
    const { getByText } = render(RuleModeControl, { ruleId: 'r', mode: 'off', source: 'stored-all' });
    expect(getByText('Set by migration')).toBeTruthy();
  });

  it('holds still while a change is saving', () => {
    const { container } = render(RuleModeControl, { ruleId: 'r', mode: 'off', source: 'default', busy: true });
    expect(radios(container).every((r) => r.disabled)).toBe(true);
    expect(container.querySelector('[aria-busy="true"]')).not.toBeNull();
  });
});
