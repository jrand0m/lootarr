// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { render } from '@testing-library/svelte';
import ChatSpan from './ChatSpan.svelte';
import type { ChatSpan as Span } from '../../../../telegram/types';

const shown = (span: Span) => render(ChatSpan, { span }).container;

describe('ChatSpan', () => {
  it('shows plain text as text, markup included', () => {
    const c = shown({ text: '<b>x</b> & y' });
    expect(c.textContent).toBe('<b>x</b> & y');
    expect(c.querySelector('b, strong, em, code, a')).toBeNull();
  });

  it('sets bold, italic and code in their own elements', () => {
    expect(shown({ text: 'Dune', style: 'bold' }).querySelector('strong')?.textContent).toBe('Dune');
    expect(shown({ text: 'held', style: 'italic' }).querySelector('em')?.textContent).toBe('held');
    expect(shown({ text: 'k7m2', style: 'code' }).querySelector('code')?.textContent).toBe('k7m2');
  });

  it('links an https page in a new tab without handing it the opener', () => {
    const a = shown({ text: 'IMDb', style: 'link', url: 'https://www.imdb.com/title/tt1/' }).querySelector('a')!;
    expect(a.getAttribute('href')).toBe('https://www.imdb.com/title/tt1/');
    expect(a.getAttribute('target')).toBe('_blank');
    expect(a.getAttribute('rel')).toBe('noopener noreferrer');
    expect(a.textContent).toBe('IMDb');
  });

  it('shows any other address as plain text', () => {
    for (const url of ['javascript:alert(1)', 'http://example.org/', undefined]) {
      const c = shown({ text: 'page', style: 'link', url });
      expect(c.querySelector('a')).toBeNull();
      expect(c.textContent).toBe('page');
    }
  });

  it('keeps a url on a span that is not a link as text', () => {
    expect(shown({ text: 'x', style: 'bold', url: 'https://x/' }).querySelector('a')).toBeNull();
  });
});
