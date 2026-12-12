// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import Releases from '../screens/search/Releases.svelte';
import ParseTester from '../screens/search/ParseTester.svelte';
import type { AreaModule } from '../areas';

export const screens = { releases: Releases, parse: ParseTester } as unknown as AreaModule['screens'];
