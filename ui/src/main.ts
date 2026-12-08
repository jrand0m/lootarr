// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { mount } from 'svelte';
import './lib/tokens/tokens.css';
import './lib/tokens/base.css';
import App from './App.svelte';

mount(App, { target: document.getElementById('app')! });
