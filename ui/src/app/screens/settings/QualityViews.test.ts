// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import CustomFormatsView from './CustomFormatsView.svelte';
import ProfilesView from './ProfilesView.svelte';
import { formatRows, formatTest, pluginFormat, pluginProfile, profileRows, qualityChoices } from '../../../lib/storybook/quality-fixtures';

describe('CustomFormatsView', () => {
  const setup = (over: Record<string, unknown> = {}) => {
    const props = { rows: formatRows, kinds: qualityChoices.conditionKinds, onsave: vi.fn(async () => {}), ondelete: vi.fn(async () => {}),
      ontest: vi.fn(async (t: string) => formatTest(t)), ...over };
    render(CustomFormatsView, { props });
    return props;
  };

  it('lists formats with what they test and who uses them', () => {
    setup();
    expect(screen.getAllByText('Audio - PS5 Safe (AC3/EAC3/AAC)').length).toBeGreaterThan(0);
    expect(screen.getAllByText(/Audio codec is AAC, AC3 \(Dolby Digital\) or EAC3/).length).toBeGreaterThan(0);
    expect(screen.getAllByText('2 profiles').length).toBeGreaterThan(0);
  });

  it('saves a new format and shows server errors on the condition', async () => {
    const onsave = vi.fn(async () => ({ fields: {}, conditions: [{ pattern: 'not a valid regular expression' }] }));
    setup({ onsave, initialEdit: '' });
    await fireEvent.input(screen.getByLabelText(/^Name/), { target: { value: 'Broken' } });
    await fireEvent.input(screen.getByLabelText(/^Pattern/), { target: { value: '(dts' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Save format' }));
    await waitFor(() => expect(onsave).toHaveBeenCalledWith(expect.objectContaining({ name: 'Broken', conditions: [{ kind: 'title', pattern: '(dts' }] }), true));
    expect(await screen.findByText('not a valid regular expression')).toBeTruthy();
  });

  it('opens config formats read-only', () => {
    setup({ initialEdit: 'nodirectplay' });
    expect(screen.getByText('Managed by config')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Save format' })).toBeNull();
  });
});

describe('ProfilesView', () => {
  const setup = (over: Record<string, unknown> = {}) => {
    const props = { rows: profileRows, formats: formatRows, choices: qualityChoices, onsave: vi.fn(async () => {}), ondelete: vi.fn(async () => {}),
      onduplicate: vi.fn(async () => ({ key: 'hd1080pcopy' })), ...over };
    render(ProfilesView, { props });
    return props;
  };

  it('lists built-in and custom profiles with what they serve and their use', () => {
    setup();
    expect(screen.getAllByText('High ~8GB/h - PS5').length).toBeGreaterThan(0);
    expect(screen.getAllByText('TV and movies').length).toBeGreaterThan(0);
    expect(screen.getAllByText('42').length).toBeGreaterThan(0);
  });

  it('edits scores and saves the document without row facts', async () => {
    const p = setup({ initialEdit: 'tv:highps5' });
    const score = await screen.findByLabelText(/^Audio - PS5 Safe/);
    await fireEvent.input(score, { target: { value: '150' } });
    await fireEvent.blur(score);
    await fireEvent.click(screen.getByRole('button', { name: 'Save profile' }));
    await waitFor(() => expect(p.onsave).toHaveBeenCalled());
    const [doc, isNew] = (p.onsave as ReturnType<typeof vi.fn>).mock.calls[0];
    expect(isNew).toBe(false);
    expect(doc).not.toHaveProperty('items');
    expect(doc.formats.find((f: { format: string }) => f.format === 'ps5audio').score).toBe(150);
    expect(doc.formats.find((f: { format: string }) => f.format === 'nodirectplay').reject).toBe(true);
  });

  it('keeps built-ins read-only with a duplicate action', async () => {
    const p = setup({ initialEdit: 'tv:hd1080p' });
    expect(await screen.findByText('Built-in profiles stay as shipped')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Save profile' })).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: 'Duplicate' }));
    await waitFor(() => expect(p.onduplicate).toHaveBeenCalled());
  });
});

describe('plugin-managed formats and profiles', () => {
  it('locks a managed profile, names the plugin and detaches it after confirming', async () => {
    const ondetach = vi.fn(async () => {});
    render(ProfilesView, { props: { rows: [...profileRows, pluginProfile], formats: formatRows, choices: qualityChoices,
      onsave: vi.fn(), ondelete: vi.fn(), onduplicate: vi.fn(), ondetach, initialEdit: 'tv:directplayprofilxg1medium' } });
    expect(screen.getByText('Managed by plugin Direct-play profiles')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Save profile' })).toBeNull();
    expect(document.querySelector('[title="Managed by plugin Direct-play profiles"]')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: 'Detach' }));
    const confirm = await screen.findByRole('alertdialog', { name: 'Detach Medium · My devices?', hidden: true });
    await fireEvent.click(within(confirm).getByRole('button', { name: 'Detach', hidden: true }));
    await waitFor(() => expect(ondetach).toHaveBeenCalled());
  });

  it('locks a managed format', () => {
    render(CustomFormatsView, { props: { rows: [...formatRows, pluginFormat], kinds: qualityChoices.conditionKinds, onsave: vi.fn(),
      ondelete: vi.fn(), ontest: vi.fn(), initialEdit: pluginFormat.key } });
    expect(screen.getByText('Managed by plugin Direct-play profiles')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Save format' })).toBeNull();
  });

  it('shows changes waiting and the setup offer while there is nothing custom', () => {
    const providers = [{ id: 'directplayprofiles', name: 'Direct-play profiles', version: '1.0.0', active: true, settingsOrigin: 'db' as const,
      state: 'changesWaiting' as const, waiting: 2, formats: 8, profiles: 2 }];
    const offer = { show: false, showOnEmpty: true, installed: [], catalogue: [] };
    render(ProfilesView, { props: { rows: profileRows.filter((r) => r.builtin), formats: [], choices: qualityChoices, onsave: vi.fn(),
      ondelete: vi.fn(), onduplicate: vi.fn(), providers, offer } });
    expect(screen.getByText('Direct-play profiles has 2 changes waiting')).toBeTruthy();
    expect(screen.getByText('Set up quality for the devices you watch on')).toBeTruthy();
  });
});
