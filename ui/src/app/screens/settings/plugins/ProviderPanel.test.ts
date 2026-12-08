// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import ProviderPanel from './ProviderPanel.svelte';
import type { ProviderDetail, ProviderPreview } from '../../../api/types';

const detail: ProviderDetail = {
  id: 'directplayprofiles', name: 'Direct-play profiles', version: '1.0.0', active: true, settingsOrigin: 'db', state: 'ok', waiting: 0,
  formats: 0, profiles: 0, applyUpdates: 'ask', detached: ['g1playson'], reattachable: [],
  settings: { g1Sizes: ['medium'] },
  schema: { fields: [{ key: 'g1Sizes', type: 'list<enum>', label: 'Sizes', minItems: 1, options: [{ value: 'medium', label: 'Medium' }, { value: 'high', label: 'High' }] }] },
};

const preview: ProviderPreview = {
  planId: 'p1', summary: ['1 profile for series and movies: Medium · PS5'], warnings: [{ code: 'limitingDevice', text: 'PS5 limits this group.' }],
  explain: [{ title: 'PS5: what plays', lines: ['Video: H.264'] }],
  plan: { planId: 'p1', entries: [{ type: 'profile', key: 'directplayprofilxg1medium', localKey: 'g1medium', name: 'Medium · PS5', action: 'create', usedBy: 0 }],
    adoption: [
      { declaredKey: 'g1nosound', name: "Won't play on PS5: sound", targetKey: 'audiops5', targetName: 'Audio - PS5 Incompatible (DTS/TrueHD)', type: 'format', match: 'sameContent', usedBy: 1 },
      { declaredKey: 'g1medium', name: 'Medium · PS5', targetKey: 'mediumps5', targetName: 'Medium ~3GB/h - PS5', type: 'profile', match: 'sameName', usedBy: 30 },
    ] },
};

const props = (over: Record<string, unknown> = {}) => ({
  detail, onpreview: vi.fn(async () => preview), onsave: vi.fn(async () => {}), onapply: vi.fn(async () => {}),
  onreattach: vi.fn(async () => preview), ...over,
});

describe('ProviderPanel', () => {
  it('previews the plan with summary, warnings and look-alikes, and saves with Keep by default', async () => {
    const p = props();
    render(ProviderPanel, { props: p });
    await fireEvent.click(screen.getByRole('button', { name: 'Preview' }));
    expect(await screen.findByText('1 profile for series and movies: Medium · PS5')).toBeTruthy();
    expect(screen.getByText('PS5 limits this group.')).toBeTruthy();
    expect(screen.getAllByText('Audio - PS5 Incompatible (DTS/TrueHD)').length).toBeGreaterThan(0);
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(p.onsave).toHaveBeenCalledWith({ settings: { g1Sizes: ['medium'] }, applyUpdates: 'ask', planId: 'p1', choices: [] }));
  });

  it('confirms a replace with the number of items that move', async () => {
    const p = props();
    render(ProviderPanel, { props: p });
    await fireEvent.click(screen.getByRole('button', { name: 'Preview' }));
    await screen.findByText('1 profile for series and movies: Medium · PS5');
    const group = screen.getByRole('radiogroup', { name: 'What to do with Medium ~3GB/h - PS5' });
    await fireEvent.click(within(group).getByRole('radio', { name: 'Replace' }));
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    const dlg = await screen.findByRole('alertdialog', { name: 'Move items to the new profiles?', hidden: true });
    expect(dlg.textContent).toContain('30 items move from Medium ~3GB/h - PS5 to Medium · PS5');
    await fireEvent.click(within(dlg).getByRole('button', { name: 'Save and move', hidden: true }));
    await waitFor(() => expect(p.onsave).toHaveBeenCalledWith(expect.objectContaining({ choices: [{ declaredKey: 'g1medium', targetKey: 'mediumps5', action: 'replace' }] })));
  });

  it('shows a changed plan for review instead of saving it', async () => {
    const again = { ...preview, planId: 'p2' };
    render(ProviderPanel, { props: props({ onsave: vi.fn(async () => again) }) });
    await fireEvent.click(screen.getByRole('button', { name: 'Preview' }));
    await screen.findByText('1 profile for series and movies: Medium · PS5');
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('The plan changed')).toBeTruthy();
  });

  it('lists detached objects with Re-attach and locks config-managed settings', async () => {
    const p = props({ detail: { ...detail, settingsOrigin: 'config' } });
    render(ProviderPanel, { props: p });
    expect(screen.getByText('detached, not maintained')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: 'Re-attach' }));
    expect(p.onreattach).toHaveBeenCalledWith(['g1playson']);
    await fireEvent.click(screen.getByRole('button', { name: 'Preview' }));
    await screen.findByText('1 profile for series and movies: Medium · PS5');
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull();
  });
});
