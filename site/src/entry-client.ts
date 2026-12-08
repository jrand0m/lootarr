// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { hydrate } from 'svelte';
import '../../ui/src/lib/tokens/tokens.css';
import '../../ui/src/lib/tokens/base.css';
import './site.css';
import Root from './Root.svelte';
import { pageLoaders } from './pages';

const path = document.body.dataset.page ?? '/';
const { default: page } = await (pageLoaders[path] ?? pageLoaders['/404/'])();
hydrate(Root, { target: document.getElementById('app')!, props: { path, page } });
