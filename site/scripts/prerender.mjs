// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Writes one pre-rendered HTML file per route into dist/site, from the client build (assets,
// shell) and the server build (render).
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { fill } from './shell.mjs';

const dist = join(dirname(fileURLToPath(import.meta.url)), '..', 'dist');
const out = join(dist, 'site');
const shell = readFileSync(join(out, 'index.html'), 'utf8');
const { render, paths } = await import(pathToFileURL(join(dist, 'server', 'entry-server.js')).href);

for (const path of paths) {
  const page = render(path);
  const html = fill(shell, page);
  const file = path === '/404/' ? join(out, '404.html') : join(out, path, 'index.html');
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, html);
  console.log(`  ${path} → ${file.slice(out.length + 1)}`);
}
rmSync(join(dist, 'server'), { recursive: true, force: true });
