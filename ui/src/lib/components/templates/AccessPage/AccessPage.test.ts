// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, it, expect } from 'vitest';
import { render } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import AccessPage from './AccessPage.svelte';

describe('AccessPage', () => {
  it('renders one main column with the title, form and footer', () => {
    const children = createRawSnippet(() => ({ render: () => '<form aria-label="Sign in"><input aria-label="Password" /></form>' }));
    const footer = createRawSnippet(() => ({ render: () => '<p>Signed in by your reverse proxy</p>' }));
    const { getByRole, getByText } = render(AccessPage, { title: 'Sign in to lootarr', children, footer });
    const main = getByRole('main');
    expect(main.querySelector('h1')!.textContent).toBe('Sign in to lootarr');
    expect(getByRole('form', { name: 'Sign in' })).toBeTruthy();
    expect(getByText('Signed in by your reverse proxy')).toBeTruthy();
    expect(getByRole('banner').textContent).toContain('lootarr');
  });
});
