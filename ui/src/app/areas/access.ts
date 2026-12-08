// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import FirstRun from '../screens/access/FirstRun.svelte';
import SignIn from '../screens/access/SignIn.svelte';
import type { AreaModule } from '../areas';

export const screens = { setup: FirstRun, login: SignIn } as unknown as AreaModule['screens'];
