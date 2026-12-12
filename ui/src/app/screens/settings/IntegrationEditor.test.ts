// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import IntegrationEditor from './IntegrationEditor.svelte';
import type { IntegrationInput, IntegrationRow } from '../../api/types';
import type { Refusal } from './integrations';
import { integrationFailed, integrationManifests, rowsOf } from '../../../lib/storybook/integration-fixtures';

const [harbour, dockside] = rowsOf('downloadClients');

function setup(over: { row?: IntegrationRow; answers?: (Refusal | void)[]; initialPlugin?: string } = {}) {
  const answers = [...(over.answers ?? [])];
  const onsave = vi.fn(async (_: IntegrationInput) => answers.shift());
  const onclose = vi.fn();
  render(IntegrationEditor, { props: {
    open: true, section: 'downloadClients', noun: 'download client', manifests: integrationManifests, rows: [harbour, dockside],
    row: over.row, initialPlugin: over.initialPlugin, onsave, onclose,
  } });
  return { onsave, onclose };
}

async function fillAdd() {
  await fireEvent.input(screen.getByLabelText(/^Key/), { target: { value: 'attic' } });
  await fireEvent.input(screen.getByLabelText(/^Address/), { target: { value: 'http://attic:8080' } });
  await fireEvent.click(screen.getByRole('button', { name: 'Test and add' }));
}

describe('IntegrationEditor', () => {
  it('adds an object of the chosen type and closes once it is saved', async () => {
    const { onsave, onclose } = setup();
    await fireEvent.change(screen.getByLabelText(/^Type/), { target: { value: 'qbittorrent' } });
    await fillAdd();
    await waitFor(() => expect(onclose).toHaveBeenCalled());
    expect(onsave.mock.calls[0][0]).toMatchObject({ key: 'attic', plugin: 'qbittorrent', settings: { url: 'http://attic:8080' } });
  });

  it('returns focus to the button that opened it once a save goes through, and on cancel', async () => {
    for (const finish of [fillAdd, () => fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))]) {
      const opener = document.body.appendChild(document.createElement('button'));
      opener.focus();
      const { onclose } = setup({ initialPlugin: 'qbittorrent' });
      await finish();
      await waitFor(() => expect(onclose).toHaveBeenCalled());
      expect(document.activeElement).toBe(opener);
      cleanup();
      opener.remove();
    }
  });

  it('shows the fields the server refused and keeps the dialog open', async () => {
    const { onclose } = setup({ initialPlugin: 'qbittorrent', answers: [{ fields: { url: 'must be an http(s) address' }, message: 'invalid' }] });
    await fillAdd();
    await screen.findByText('must be an http(s) address');
    expect(onclose).not.toHaveBeenCalled();
  });

  it('asks before keeping an object whose test failed, then saves it anyway', async () => {
    const { onsave, onclose } = setup({ initialPlugin: 'qbittorrent', answers: [{ test: integrationFailed }, undefined] });
    await fillAdd();
    await screen.findByText('Save although the test failed?');
    expect(screen.getAllByText(/the client refused the password/).length).toBeGreaterThan(0);
    await fireEvent.click(screen.getByRole('button', { name: 'Save anyway' }));
    await waitFor(() => expect(onclose).toHaveBeenCalled());
    expect(onsave).toHaveBeenCalledTimes(2);
    expect(onsave.mock.calls[1][0]).toMatchObject({ key: 'attic', plugin: 'qbittorrent', saveAnyway: true });
  });

  it('edits an object added here with its stored secrets masked and left out unless retyped', async () => {
    const { onsave } = setup({ row: dockside });
    expect((screen.getByLabelText(/^Address/) as HTMLInputElement).value).toBe('http://dockside:8085');
    expect((screen.getByLabelText(/^API key/) as HTMLInputElement).value).toBe('');
    await fireEvent.input(screen.getByLabelText(/^Address/), { target: { value: 'http://dockside:9090' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Test and save' }));
    await waitFor(() => expect(onsave).toHaveBeenCalled());
    const sent = onsave.mock.calls[0][0];
    expect(sent.settings).toMatchObject({ url: 'http://dockside:9090' });
    expect(sent.settings).not.toHaveProperty('apiKey');
  });

  it('opens an object from the config file read-only with where to change it', () => {
    setup({ row: harbour });
    expect(screen.getByText('Managed by config')).toBeTruthy();
    expect(screen.getByText('downloadClients.harbourbox')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Test and save' })).toBeNull();
  });
});
