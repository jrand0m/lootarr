import type { Component } from 'svelte';
import Home from './pages/Home.svelte';
import Install from './pages/Install.svelte';
import FirstRun from './pages/FirstRun.svelte';
import Configuration from './pages/Configuration.svelte';
import Plugins from './pages/Plugins.svelte';
import Verify from './pages/Verify.svelte';
import NotFound from './pages/NotFound.svelte';

export interface Route {
  path: string;
  /** Short name for navigation. */
  nav: string;
  title: string;
  description: string;
  component: Component;
  docs: boolean;
}

export const routes: Route[] = [
  { path: '/', nav: 'Overview', title: 'lootarr: one lean binary for your whole media stack', docs: false, component: Home,
    description: 'lootarr finds, downloads, imports and organises movies, TV and music, with its own indexer manager, in one static binary that idles at about 20 MiB.' },
  { path: '/docs/install/', nav: 'Install', title: 'Install lootarr', docs: true, component: Install,
    description: 'Copy-paste setup for Docker, Podman, Linux packages, systemd, Windows, macOS and NAS.' },
  { path: '/docs/first-run/', nav: 'First run', title: 'First run and migration', docs: true, component: FirstRun,
    description: 'Set the admin password, then bring an existing Sonarr, Radarr, Lidarr or Prowlarr installation across.' },
  { path: '/docs/configuration/', nav: 'Configuration', title: 'Configuration', docs: true, component: Configuration,
    description: 'One source per start: a YAML file, arguments or LOOTARR_ variables, with secrets as references.' },
  { path: '/docs/plugins/', nav: 'Plugins', title: 'Plugin modules', docs: true, component: Plugins,
    description: 'Add download clients as sandboxed WebAssembly modules, without a new build.' },
  { path: '/docs/verify/', nav: 'Verify a release', title: 'Verify a release', docs: true, component: Verify,
    description: 'Checksums, build attestations, SBOMs, the cosign signature and a byte-for-byte rebuild.' },
];

export const notFound: Route = { path: '/404/', nav: 'Not found', title: 'Page not found · lootarr', docs: false, component: NotFound,
  description: 'This page does not exist.' };

export const docs = routes.filter((r) => r.docs);

export function routeFor(path: string): Route {
  return routes.find((r) => r.path === path) ?? notFound;
}
