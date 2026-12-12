// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import type { Preview } from '@storybook/svelte-vite';
import '../src/lib/tokens/tokens.css';
import '../src/lib/tokens/base.css';

const preview: Preview = {
  parameters: {
    layout: 'padded',
    a11y: { test: 'error' },
    // Page stories pin these through `globals.viewport` (375 px phone, 1160 px narrow desktop, 1280 px desktop).
    viewport: {
      options: {
        phone: { name: 'Phone 375', styles: { width: '375px', height: '812px' }, type: 'mobile' },
        narrow: { name: 'Narrow desktop 1160', styles: { width: '1160px', height: '800px' }, type: 'desktop' },
        desktop: { name: 'Desktop 1280', styles: { width: '1280px', height: '800px' }, type: 'desktop' },
      },
    },
  },
  globalTypes: {
    theme: {
      description: 'Colour theme',
      toolbar: { title: 'Theme', items: ['light', 'dark'], dynamicTitle: true },
    },
  },
  initialGlobals: { theme: 'light' },
  decorators: [
    (story, ctx) => {
      document.documentElement.dataset.theme = ctx.globals.theme;
      return story();
    },
  ],
};
export default preview;
