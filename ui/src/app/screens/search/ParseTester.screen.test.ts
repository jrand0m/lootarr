// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import ParseTester from './ParseTester.svelte';
import { appContextKey } from '../../context.svelte';
import { profileDocs, titleReadings } from '../../../lib/storybook/search-fixtures';

function mount(o: { fail?: boolean } = {}) {
  const api = {
    list: vi.fn(async () => profileDocs),
    post: vi.fn(async (_path: string, body: { titles: string[] }) => {
      if (o.fail) throw new Error('the server is restarting');
      return { results: body.titles.map((t) => titleReadings.find((r) => r.title === t) ?? { ...titleReadings[0], title: t }) };
    }),
  };
  render(ParseTester, { context: new Map([[appContextKey, { api }]]) });
  return api;
}

beforeEach(() => history.replaceState(null, '', '#/search/parse'));

describe('Search › Parse tester screen', () => {
  it('asks for a title before reading anything', () => {
    const api = mount();
    expect(screen.getByText('Paste a title above to see how it is read.')).toBeTruthy();
    expect(api.post).not.toHaveBeenCalled();
  });

  it('reads the title of the page link with its fields, formats and profile scores', async () => {
    history.replaceState(null, '', `#/search/parse?title=${encodeURIComponent(titleReadings[0].title)}`);
    const api = mount();
    await screen.findByRole('heading', { level: 2, name: titleReadings[0].title });
    expect(api.post).toHaveBeenCalledWith('customformats/test', { titles: [titleReadings[0].title] });
    expect(screen.getByText('Not in the title: Edition, Version')).toBeTruthy();
    expect(screen.getByText('1 of 1 condition matches', { selector: '.detail' })).toBeTruthy();
    await waitFor(() => expect(screen.getAllByText('HD 1080p').length).toBeGreaterThan(0));
    expect(screen.queryByText('Lossless')).toBeNull();
  });

  it('reads every title of the box in one request and keeps the first in the page link', async () => {
    vi.useFakeTimers();
    try {
      const api = mount();
      const box = screen.getByRole('textbox', { name: 'Release titles' });
      const text = `${titleReadings[0].title}\n\n${titleReadings[2].title}`;
      await fireEvent.input(box, { target: { value: text } });
      await vi.advanceTimersByTimeAsync(300);
      expect(api.post).toHaveBeenCalledTimes(1);
      expect(api.post).toHaveBeenCalledWith('customformats/test', { titles: [titleReadings[0].title, titleReadings[2].title] });
      expect(location.hash.startsWith('#/search/parse?')).toBe(true);
      expect(new URLSearchParams(location.hash.split('?')[1]).get('title')).toBe(titleReadings[0].title);
    } finally {
      vi.useRealTimers();
    }
    await screen.findByRole('heading', { level: 2, name: titleReadings[2].title });
    expect(screen.getAllByText('Lossless').length).toBeGreaterThan(0);
    expect(screen.getByText('Read 2 titles')).toBeTruthy();
  });

  it('says when the titles could not be read', async () => {
    history.replaceState(null, '', '#/search/parse?title=Dockside');
    mount({ fail: true });
    await screen.findByText('Couldn\'t test this: the server is restarting');
  });
});
