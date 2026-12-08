// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Page components by route. The server render imports them all; the browser loads only the
// page it hydrates.
import type { Component } from 'svelte';

export const pageLoaders: Record<string, () => Promise<{ default: Component }>> = {
  '/': () => import('./Home.svelte'),
  '/docs/install/': () => import('./Install.svelte'),
  '/docs/first-run/': () => import('./FirstRun.svelte'),
  '/docs/configuration/': () => import('./Configuration.svelte'),
  '/docs/plugins/': () => import('./Plugins.svelte'),
  '/docs/verify/': () => import('./Verify.svelte'),
  '/404/': () => import('./NotFound.svelte'),
};
