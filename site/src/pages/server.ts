// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import type { Component } from 'svelte';
import Home from './Home.svelte';
import Install from './Install.svelte';
import FirstRun from './FirstRun.svelte';
import Configuration from './Configuration.svelte';
import Plugins from './Plugins.svelte';
import Verify from './Verify.svelte';
import NotFound from './NotFound.svelte';

export const pages: Record<string, Component> = {
  '/': Home,
  '/docs/install/': Install,
  '/docs/first-run/': FirstRun,
  '/docs/configuration/': Configuration,
  '/docs/plugins/': Plugins,
  '/docs/verify/': Verify,
  '/404/': NotFound,
};
