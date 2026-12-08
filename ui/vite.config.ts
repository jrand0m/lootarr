// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { chatSources } from './.storybook/chat-sources.ts';

export default defineConfig({
  plugins: [svelte()],
  base: './',
  build: {
    outDir: '../internal/web/dist',
    emptyOutDir: true,
    target: 'es2022',
    cssCodeSplit: false,
    reportCompressedSize: true,
  },
  server: { proxy: { '/api': 'http://localhost:8090' } },
  test: { alias: chatSources, environment: 'jsdom', include: ['src/**/*.test.ts'], setupFiles: ['src/test-setup.ts'], testTimeout: process.env.CI ? 30000 : 5000 },
  resolve: process.env.VITEST ? { conditions: ['browser'] } : undefined,
});
