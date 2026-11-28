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
