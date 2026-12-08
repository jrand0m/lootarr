// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { readFileSync } from 'node:fs';
import { defineConfig, type Plugin } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { fill } from './scripts/shell.mjs';

// Pages are rendered on the server side at build time (scripts/prerender.mjs). In development
// the same render runs per request, so `just site dev` shows exactly what the build writes.
function devRender(): Plugin {
  return {
    name: 'site-dev-render',
    configureServer(server) {
      return () => {
        server.middlewares.use(async (req, res, next) => {
          const url = (req.url ?? '/').split('?')[0];
          if (req.method !== 'GET' || /\.[a-z0-9]+$/i.test(url) || url.startsWith('/@')) return next();
          try {
            const shell = await server.transformIndexHtml(url, readFileSync('index.html', 'utf8'));
            const { render } = await server.ssrLoadModule('/src/entry-server.ts');
            const page = render(url);
            res.statusCode = page.status;
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end(fill(shell, page));
          } catch (e) {
            server.ssrFixStacktrace(e as Error);
            next(e);
          }
        });
      };
    },
  };
}

export default defineConfig(({ isSsrBuild }) => ({
  plugins: [svelte(), devRender()],
  base: process.env.SITE_BASE || '/',
  appType: 'custom',
  resolve: { dedupe: ['svelte'], ...(process.env.VITEST ? { conditions: ['browser'] } : {}) },
  server: { port: 5190, strictPort: true, fs: { allow: ['..'] } },
  preview: { port: 5191, strictPort: true },
  build: {
    target: 'es2022', cssCodeSplit: false, emptyOutDir: true, reportCompressedSize: true,
    rollupOptions: isSsrBuild ? undefined : { input: 'index.html' },
  },
  test: { environment: 'jsdom', include: ['src/**/*.test.ts'] },
}));
